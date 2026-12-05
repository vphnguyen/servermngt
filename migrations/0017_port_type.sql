-- Loại port (quang, đồng...): khai báo ở model switch (nhập tay, gợi ý giá trị có sẵn);
-- port của model server chọn trong các loại đã có ở model switch. Dùng để lọc switch khi cắm dây.
ALTER TABLE switch_models ADD COLUMN port_type TEXT;
ALTER TABLE server_model_ports ADD COLUMN port_type TEXT;
-- Mô tả model server (văn bản tự do, không bắt buộc).
ALTER TABLE server_models ADD COLUMN description TEXT;
-- Số hàng port khi vẽ mặt switch (mặc định 2 hàng: port chẵn hàng trên, lẻ hàng dưới).
ALTER TABLE switch_models ADD COLUMN port_rows INTEGER NOT NULL DEFAULT 2;
