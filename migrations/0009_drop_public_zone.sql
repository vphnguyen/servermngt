-- Không có zone "Public": Public là thuộc tính của VLAN. "Chưa phân loại" nghĩa là chưa có zone.
-- Subnet đang mang hai zone này → bỏ zone (subnet chưa có VLAN đã nằm trong mục cần chuẩn hóa từ 0007);
-- subnet mang zone "Public" ghi thêm một mục để gán VLAN Public. Rồi xóa hai zone (nếu không VLAN nào dùng).

INSERT INTO pending_issues(kind, target, detail, todo)
SELECT 'VLAN', r.cidr,
       'Subnet mang zone "Public" (đã bỏ): Public là thuộc tính của VLAN, không phải zone',
       'Gán một VLAN Public cho subnet'
  FROM ip_ranges r JOIN zones z ON z.id = r.zone_id
 WHERE lower(z.name) = 'public';

UPDATE ip_ranges SET zone_id = NULL
 WHERE zone_id IN (SELECT id FROM zones WHERE lower(name) IN ('public', 'chưa phân loại'));

DELETE FROM zones
 WHERE lower(name) IN ('public', 'chưa phân loại')
   AND id NOT IN (SELECT zone_id FROM vlans WHERE zone_id IS NOT NULL);
