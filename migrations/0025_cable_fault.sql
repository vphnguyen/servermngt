-- Đánh dấu dây lỗi: cờ trên từng dây (connections), kèm ghi chú, ai / lúc nào đánh dấu,
-- và mục "cần chuẩn hóa" được tạo tự động (bỏ đánh dấu → mục đó được đánh dấu đã xử lý).
ALTER TABLE connections ADD COLUMN fault_at TEXT;      -- UTC 'YYYY-MM-DD HH:MM:SS'; NULL = dây bình thường
ALTER TABLE connections ADD COLUMN fault_by TEXT;
ALTER TABLE connections ADD COLUMN fault_note TEXT;
ALTER TABLE connections ADD COLUMN fault_issue_id INTEGER REFERENCES pending_issues(id) ON DELETE SET NULL;
