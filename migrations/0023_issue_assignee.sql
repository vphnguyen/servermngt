-- Mục "cần chuẩn hóa" giao cho một người dùng: người đó vào Tổng quan sẽ thấy popup danh sách việc của mình.
-- Xóa người dùng → mục trở về chưa giao.
ALTER TABLE pending_issues ADD COLUMN assignee_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX idx_issues_assignee ON pending_issues(assignee_id) WHERE resolved_at IS NULL;
