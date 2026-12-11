-- Màu hiển thị theo model (quyết định 2026-12-11): màu server/switch ở Rack view, màu dây theo port model server.
-- NULL = màu mặc định của giao diện. Giá trị dạng '#rrggbb'.

ALTER TABLE server_models ADD COLUMN color TEXT;
ALTER TABLE switch_models ADD COLUMN color TEXT;
ALTER TABLE server_model_ports ADD COLUMN color TEXT;
