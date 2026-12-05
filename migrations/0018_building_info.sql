-- Building: địa chỉ và mô tả (văn bản tự do, không bắt buộc). Nơi khác hiển thị "Tên (Mô tả)".
ALTER TABLE buildings ADD COLUMN address TEXT;
ALTER TABLE buildings ADD COLUMN description TEXT;
