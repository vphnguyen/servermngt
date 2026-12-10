-- migrate:no-foreign-keys
-- VLAN Public / Local được thuộc zone (không bắt buộc) — quyết định 2026-12-10.
-- Public không được thuộc zone DMZ (kiểm ở domain vì CHECK không nhìn sang bảng zones).
-- VLAN không Public, không Local vẫn bắt buộc có zone. SQLite không sửa CHECK bằng ALTER → dựng lại bảng.

CREATE TABLE vlans_new (
  id         INTEGER PRIMARY KEY,
  vlan_no    INTEGER NOT NULL UNIQUE CHECK (vlan_no BETWEEN 1 AND 4094),
  is_public  INTEGER NOT NULL DEFAULT 0,
  is_local   INTEGER NOT NULL DEFAULT 0,
  zone_id    INTEGER REFERENCES zones(id),
  note       TEXT,
  label      TEXT,
  CHECK (is_public + is_local <= 1),
  CHECK (is_public + is_local = 1 OR zone_id IS NOT NULL)
);

INSERT INTO vlans_new (id, vlan_no, is_public, is_local, zone_id, note, label)
SELECT id, vlan_no, is_public, is_local, zone_id, note, label FROM vlans;

DROP TABLE vlans;
ALTER TABLE vlans_new RENAME TO vlans;
