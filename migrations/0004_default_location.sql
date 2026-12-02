-- Site/building "Chưa rõ" (mặc định): không xóa được; nhận building/DC khi xóa site/building khác.
-- Chỉ đánh dấu bản ghi có sẵn từ import; nếu chưa có thì tạo khi cần (lúc xóa).
ALTER TABLE sites ADD COLUMN is_default INTEGER NOT NULL DEFAULT 0;
ALTER TABLE buildings ADD COLUMN is_default INTEGER NOT NULL DEFAULT 0;

UPDATE sites SET is_default = 1 WHERE name = 'Chưa rõ (site)';
UPDATE buildings SET is_default = 1
 WHERE name = 'Chưa rõ (building)'
   AND site_id = (SELECT id FROM sites WHERE is_default = 1);

CREATE UNIQUE INDEX idx_sites_default ON sites(is_default) WHERE is_default = 1;
CREATE UNIQUE INDEX idx_buildings_default ON buildings(is_default) WHERE is_default = 1;
