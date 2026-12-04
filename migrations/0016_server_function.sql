-- Function của server (vai trò/chức năng: web, db, k8s-worker...), văn bản tự do như Nhóm.
ALTER TABLE servers ADD COLUMN function_name TEXT;
