-- Ngày tạo subnet (YYYY-MM-DD), sửa được. Subnet đã có: lấy ngày sớm nhất trong lịch sử của nó (giờ VN, UTC+7);
-- không có lịch sử thì để trống.
ALTER TABLE ip_ranges ADD COLUMN created_on TEXT;

UPDATE ip_ranges
   SET created_on = (SELECT date(min(h.at), '+7 hours') FROM history h
                      WHERE h.object_type = 'range' AND h.object_id = ip_ranges.id);
