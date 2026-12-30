-- Mục "cần chuẩn hóa" giao cho mọi người: mọi người dùng vào Tổng quan đều thấy trong popup.
-- assign_all = 1 thì assignee_id để NULL.
ALTER TABLE pending_issues ADD COLUMN assign_all INTEGER NOT NULL DEFAULT 0 CHECK (assign_all IN (0, 1));
