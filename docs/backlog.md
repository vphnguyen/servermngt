# Việc chờ làm

Ghi các việc chủ dự án đã yêu cầu nhưng hẹn làm sau. Làm xong thì xóa dòng và ghi quyết định vào `decisions.md`.

## Backup / restore DB lên S3 (yêu cầu 2026-12-02)

Đặc tả đã có CronJob backup hằng ngày (mốc 6). Bổ sung thêm **tùy chọn backup và restore theo yêu cầu**:

- **Backup ngay**: tạo bản sao nhất quán của SQLite (`VACUUM INTO` hoặc online backup API — không copy file thô khi đang có WAL), tính SHA-256, đẩy lên S3 kèm file checksum. Tên file có thời gian UTC.
- **Danh sách bản backup** trên S3 (thời gian, kích thước, checksum).
- **Restore** từ một bản backup: tải về, kiểm checksum, kiểm `PRAGMA integrity_check` và phiên bản migration, backup bản hiện tại trước khi thay, rồi thay DB (cần dừng ghi — app chạy 1 replica).
- Giao diện: chỉ role Quản trị (ví dụ mục "Backup" trong Settings), restore có hộp xác nhận. Có thêm lệnh CLI `servermngt backup` / `servermngt restore` để dùng trong CronJob và khi app không lên được.
- Cấu hình S3 (endpoint, bucket, prefix, region, access key) lấy từ biến môi trường / Secret K8s, **không lưu trong DB**.
- Ghi `history` cho backup và restore.

Câu hỏi cần chốt khi làm: giữ bao nhiêu bản (retention), S3 nào (AWS hay MinIO/Ceph nội bộ), restore có cần chọn được từng bản hay chỉ bản mới nhất.
