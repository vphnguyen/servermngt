-- 1. Khóa tài khoản thay cho xóa (history.user_id tham chiếu users nên không xóa được người đã thao tác).
-- 2. Bảng cấu hình chung dạng khóa → giá trị (cấu hình backup S3, lần backup tự động gần nhất...).
ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN created_at TEXT;
ALTER TABLE users ADD COLUMN last_login_at TEXT;

CREATE TABLE app_settings (
  key    TEXT PRIMARY KEY,
  value  TEXT NOT NULL
);

CREATE INDEX idx_history_at ON history(at);
