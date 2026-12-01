# Nhật ký quyết định

Ghi các quyết định thiết kế và cách hiểu đặc tả (`docs/spec.md`) khi đặc tả chưa nói rõ.
Mới nhất ở trên. Quyết định đánh dấu **(cần duyệt)** là Claude tự chọn, chủ dự án chưa xác nhận.

| Ngày | Quyết định | Lý do |
|---|---|---|
| 2026-12-02 | Dùng graphify (knowledge graph của repo) cho Claude Code. `graphify-out/` không commit (mỗi máy tự build); hook Claude để ở `.claude/settings.local.json` vì chứa đường dẫn tuyệt đối của máy; git hook tự `graphify update` sau commit. | Giúp Claude tra cứu code/đặc tả nhanh hơn mà không đưa file sinh tự động và cấu hình riêng máy vào repo. |
| 2026-12-02 | Bỏ cột `servers.name` (migration 0003). 14 server đang có tên (hostname như `hcm02-nvme-n01`) được chuyển vào đầu ghi chú dạng `Tên: <tên>` để không mất dữ liệu. | Yêu cầu của chủ dự án: không cần cột tên. |
| 2026-12-02 | Đổi "template" thành **model** ở cả giao diện, code và DB (migration 0003): `server_models`, `server_model_ports`, `switch_models`, `model_id`, `model_port_id`. Migration dựng lại bảng `servers` với `foreign_keys=OFF` và kiểm `foreign_key_check` trước khi commit. | Yêu cầu của chủ dự án. Tắt khóa ngoại để `DROP TABLE servers` không kích hoạt `ON DELETE CASCADE` xóa dây. |
| 2026-12-02 | Danh sách server: cột theo thứ tự STT, Nhóm, Vị trí, Serial, Model, Port data, Port MGMT, IP, IP MGMT, Công suất, Ghi chú. Các port **data** gộp vào một cột "Port data" (mỗi port một dòng: tên port, port switch, tên switch); port mgmt tách riêng cột "Port MGMT" đặt ngay sau. Thay cho quyết định "mỗi port một cột" cùng ngày. | Yêu cầu của chủ dự án: bảng gọn hơn. |
| 2026-12-02 | Cắm dây không ép loại port theo loại switch (port mgmt vẫn cắm được vào LEAF); form chỉ đưa switch phù hợp lên đầu danh sách. **(cần duyệt)** | Đặc tả không có quy tắc này; chặn cứng có thể vướng trường hợp đặc biệt ngoài thực tế. |
| 2026-12-02 | Range trạng thái "Không còn dùng" không cấp IP mới; IP cũ trong range đó vẫn giữ. **(cần duyệt)** | Đặc tả chỉ nêu Unlinked/Anycast/Parent không cấp IP; cấp IP từ range đã bỏ dùng là vô lý. |
| 2026-12-02 | Quy tắc 4: khi rút dây, IP chỉ bị gắn cờ cảnh báo nếu server **không còn** cắm vào switch nào thuộc cụm của range (tức IP không còn thỏa quy tắc 1). Cắm lại đúng cụm thì tự gỡ cờ. Danh sách IP bị gắn/gỡ cờ ghi vào lịch sử. **(cần duyệt)** | Server có 4 port data vào 2 switch cùng cụm; rút 1 dây mà gắn cờ mọi IP sẽ gây báo động giả. |
| 2026-12-02 | Kiểm tra "IP đã được cấp" dựa trên toàn bộ bảng `ips` (địa chỉ là duy nhất toàn hệ thống), không chỉ trong range. | Range cha/con có thể chồng nhau; tránh cấp trùng địa chỉ. |
| 2026-12-02 | Danh sách server hiển thị từng port (port0, port1, …, mgmt: port switch + tên switch), cột IP (data) và IP MGMT. *(Cách hiển thị port đã đổi, xem dòng trên.)* | Yêu cầu của chủ dự án. |
| 2026-12-02 | Giao diện dùng chữ "port" thay cho "lỗ" (ví dụ cột "Port đã cắm"). | Yêu cầu của chủ dự án. |
| 2026-12-02 | Lịch sử lưu giờ UTC (`datetime('now')` của SQLite), giao diện hiển thị theo giờ máy người xem, dạng `dd/MM/yyyy HH:mm:ss`. | Một chuẩn thời gian trong DB; định dạng ngắn mặc định của `vi-VN` cắt năm còn 2 số. |
| 2026-12-02 | Server được coi là "thu hồi" khi `rack_id` rỗng hoặc `manual_status = 'Thu hồi'`; server thu hồi không cắm dây, không gán IP được. | Khớp quy tắc 7 (thu hồi giải phóng U; khôi phục phải khai báo lại vị trí, dây, IP). |
| 2026-12-02 | Request ghi (POST/DELETE) bắt buộc `Content-Type: application/json`; cookie phiên `HttpOnly`, `SameSite=Lax`. | Chống CSRF mà không cần token riêng. |
| 2026-12-02 | Phiên đăng nhập lưu ở bảng `sessions` (migration 0002), chỉ lưu SHA-256 của token; phiên sống 12 giờ. | Lộ file DB không dùng lại được phiên; chạy 1 replica nên không cần lưu phiên ngoài DB. |
| 2026-12-02 | Không có giao diện tạo tài khoản; tài khoản đầu tiên tạo bằng lệnh `servermngt adduser`. | Bảng `users` trống sau import; cần cách tạo Quản trị đầu tiên an toàn. |
| 2026-12-02 | DB tạo bởi `tools/import_xlsx.py` (đã có bảng nhưng chưa có `schema_migrations`) được tự nhận là đã chạy `0001_init`. | Dùng ngay `servermngt.db` có sẵn mà không chạy lại schema. |
| 2026-12-02 | Nâng yêu cầu Go từ 1.22 lên 1.26. | Bản mới của `modernc.org/sqlite`, `golang.org/x/crypto`, `golang.org/x/term` yêu cầu Go ≥ 1.26. |
| 2026-12-02 | Làm `deploy/Dockerfile` ngay từ mốc 1 (sớm hơn mốc 6). | Máy dev chưa cài Go/Node; build, test, chạy đều qua Docker. Mốc 6 còn lại manifest K8s và backup S3. |
| 2026-12-02 | Đặc tả chuyển từ Claude Doc vào `docs/spec.md`; bản trong repo là bản chính. | Một nguồn sự thật, đi cùng code và lịch sử git. |
