-- Vị trí của cụm switch theo phân bậc Site → Building → DC/Hall (quyết định 2026-12-04).
-- Chỉ lưu CẤP THẤP NHẤT được chọn (đúng một trong ba cột, hoặc không cột nào = chưa khai báo);
-- cấp trên suy ra từ cấp dưới. Switch của cụm phải nằm trong vị trí này (kiểm ở internal/domain).
ALTER TABLE switch_clusters ADD COLUMN site_id INTEGER REFERENCES sites(id);
ALTER TABLE switch_clusters ADD COLUMN building_id INTEGER REFERENCES buildings(id);
ALTER TABLE switch_clusters ADD COLUMN room_id INTEGER REFERENCES rooms(id);

-- Điền sẵn từ chỗ đặt switch hiện có: cấp chung thấp nhất của mọi switch trong cụm.
UPDATE switch_clusters SET room_id = (
  SELECT CASE WHEN count(DISTINCT rk.room_id) = 1 THEN max(rk.room_id) END
    FROM switches s JOIN switch_members m ON m.switch_id = s.id JOIN racks rk ON rk.id = m.rack_id
   WHERE s.cluster_id = switch_clusters.id);

UPDATE switch_clusters SET building_id = (
  SELECT CASE WHEN count(DISTINCT rm.building_id) = 1 THEN max(rm.building_id) END
    FROM switches s JOIN switch_members m ON m.switch_id = s.id JOIN racks rk ON rk.id = m.rack_id
    JOIN rooms rm ON rm.id = rk.room_id
   WHERE s.cluster_id = switch_clusters.id)
 WHERE room_id IS NULL;

UPDATE switch_clusters SET site_id = (
  SELECT CASE WHEN count(DISTINCT b.site_id) = 1 THEN max(b.site_id) END
    FROM switches s JOIN switch_members m ON m.switch_id = s.id JOIN racks rk ON rk.id = m.rack_id
    JOIN rooms rm ON rm.id = rk.room_id JOIN buildings b ON b.id = rm.building_id
   WHERE s.cluster_id = switch_clusters.id)
 WHERE room_id IS NULL AND building_id IS NULL;
