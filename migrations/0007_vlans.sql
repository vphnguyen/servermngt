-- Danh mục VLAN (quyết định 2026-12-03, xem docs/decisions.md):
--  * VLAN: số 1–4094 duy nhất toàn hệ thống; hoặc Public (không zone), hoặc thuộc đúng một zone.
--  * Subnet: Anycast (không VLAN, không zone) hoặc thuộc một VLAN; Master Subnet miễn VLAN.
--    ip_ranges.zone_id giữ lại, luôn bằng zone của VLAN (Public → NULL).
--  * Zone bỏ cờ Public (chuyển sang VLAN) và cờ Anycast.
-- Chuyển dữ liệu cũ: tách số từ chữ vlan_name ("VLAN100", "vlan-100", "VLAN 205", "100").
-- Zone trống / "Chưa phân loại" coi như chưa có zone: subnet theo zone của VLAN (ghi lại để kiểm tra).
-- Không đọc được / thiếu / một số VLAN thuộc nhiều zone thật → để trống, ghi vào pending_issues.

CREATE TABLE vlans (
  id         INTEGER PRIMARY KEY,
  vlan_no    INTEGER NOT NULL UNIQUE CHECK (vlan_no BETWEEN 1 AND 4094),
  is_public  INTEGER NOT NULL DEFAULT 0,
  zone_id    INTEGER REFERENCES zones(id),
  note       TEXT,
  CHECK ((is_public = 1) = (zone_id IS NULL))
);
ALTER TABLE ip_ranges ADD COLUMN vlan_id INTEGER REFERENCES vlans(id);
CREATE INDEX idx_ranges_vlan ON ip_ranges(vlan_id);

-- Subnet cần VLAN (gắn cụm switch / chưa gắn): số VLAN tách được và khóa zone (P = Public, NULL = chưa có zone).
CREATE TEMP TABLE mv AS
SELECT r.id AS range_id, r.cidr, trim(coalesce(r.vlan_name, '')) AS raw,
       CASE WHEN r.s <> '' AND r.s NOT GLOB '*[^0-9]*' AND CAST(r.s AS INTEGER) BETWEEN 1 AND 4094
            THEN CAST(r.s AS INTEGER) END AS no,
       CASE WHEN lower(z.name) = 'public' THEN 'P'
            WHEN r.zone_id IS NULL OR lower(z.name) = 'chưa phân loại' THEN NULL
            ELSE 'Z' || r.zone_id END AS zkey,
       CASE WHEN lower(z.name) IN ('public', 'chưa phân loại') THEN NULL ELSE r.zone_id END AS zid,
       z.name AS zname
  FROM (SELECT id, cidr, vlan_name, zone_id,
               replace(replace(replace(replace(replace(lower(trim(coalesce(vlan_name, ''))),
                 '(public)', ''), 'vlan', ''), '-', ''), ' ', ''), '_', '') AS s
          FROM ip_ranges WHERE link IN ('Cluster', 'Unlinked')) r
  LEFT JOIN zones z ON z.id = r.zone_id;

-- Số VLAN mà các subnet dùng nó có đúng một khóa zone (count DISTINCT bỏ qua NULL).
CREATE TEMP TABLE good AS
SELECT no, min(zkey) AS zkey, min(zid) AS zid FROM mv WHERE no IS NOT NULL
 GROUP BY no HAVING count(DISTINCT zkey) = 1;

INSERT INTO vlans(vlan_no, is_public, zone_id) SELECT no, zkey = 'P', zid FROM good ORDER BY no;

UPDATE ip_ranges SET vlan_id = (
  SELECT v.id FROM mv JOIN vlans v ON v.vlan_no = mv.no WHERE mv.range_id = ip_ranges.id)
 WHERE id IN (SELECT mv.range_id FROM mv JOIN good ON good.no = mv.no);

-- Subnet đổi zone theo VLAN (trước đó zone trống / "Chưa phân loại").
INSERT INTO pending_issues(kind, target, detail, todo)
SELECT 'VLAN', mv.cidr,
       'Zone "' || coalesce(mv.zname, '(trống)') || '" đổi thành "'
         || CASE WHEN g.zkey = 'P' THEN 'vlan-' || g.no || '(public)' ELSE (SELECT name FROM zones WHERE id = g.zid) END
         || '" theo VLAN ' || g.no,
       'Kiểm tra lại'
  FROM mv JOIN good g ON g.no = mv.no WHERE mv.zkey IS NULL
 ORDER BY mv.cidr;

UPDATE ip_ranges SET zone_id = (SELECT zone_id FROM vlans WHERE vlans.id = ip_ranges.vlan_id) WHERE vlan_id IS NOT NULL;

INSERT INTO pending_issues(kind, target, detail, todo)
SELECT 'VLAN', cidr,
       CASE WHEN raw = '' THEN 'Subnet chưa có VLAN'
            WHEN no IS NULL THEN 'Không đọc được số VLAN từ "' || raw || '"'
            WHEN NOT EXISTS (SELECT 1 FROM mv m2 WHERE m2.no = mv.no AND m2.zkey IS NOT NULL)
              THEN 'VLAN ' || no || ': các subnet chưa có zone nên không biết VLAN là Public hay thuộc zone nào'
            ELSE 'VLAN ' || no || ' đang dùng ở subnet thuộc nhiều zone khác nhau' END,
       'Tạo VLAN ở tab VLAN (Public hoặc thuộc zone) rồi gán cho subnet'
  FROM mv WHERE no IS NULL OR no NOT IN (SELECT no FROM good)
 ORDER BY cidr;

-- Anycast: không zone. Ghi lại zone bị bỏ.
INSERT INTO pending_issues(kind, target, detail, todo)
SELECT 'VLAN', r.cidr, 'Subnet Anycast đã được bỏ zone "' || z.name || '" (Anycast không có zone)', 'Kiểm tra lại nếu cần'
  FROM ip_ranges r JOIN zones z ON z.id = r.zone_id WHERE r.link = 'Anycast';
UPDATE ip_ranges SET zone_id = NULL WHERE link = 'Anycast';

-- Zone "Public" thay bằng VLAN Public: xóa nếu không còn subnet nào dùng.
DELETE FROM zones WHERE lower(name) = 'public' AND NOT EXISTS (SELECT 1 FROM ip_ranges r WHERE r.zone_id = zones.id);

DROP TABLE mv;
DROP TABLE good;
ALTER TABLE zones DROP COLUMN is_public;
ALTER TABLE zones DROP COLUMN is_anycast;
