-- 1. Zone đánh dấu được DMZ / Public / Anycast (độc lập nhau), có ghi chú.
-- 2. Danh sách "cần chuẩn hóa" (pending_issues) đánh dấu được đã xử lý.
ALTER TABLE zones ADD COLUMN is_dmz INTEGER NOT NULL DEFAULT 0;
ALTER TABLE zones ADD COLUMN is_public INTEGER NOT NULL DEFAULT 0;
ALTER TABLE zones ADD COLUMN is_anycast INTEGER NOT NULL DEFAULT 0;
ALTER TABLE zones ADD COLUMN note TEXT;

-- Dữ liệu import: zone tên DMZ-... là DMZ, zone "Public" là public.
UPDATE zones SET is_dmz = 1 WHERE upper(name) LIKE 'DMZ%';
UPDATE zones SET is_public = 1 WHERE lower(name) = 'public';

ALTER TABLE pending_issues ADD COLUMN resolved_at TEXT;
ALTER TABLE pending_issues ADD COLUMN resolved_by TEXT;
