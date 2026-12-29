# Đặc tả: Website quản lý Server & IP

Dec 1, 2026 · @Nguyenvp

**Đã chuyển sang repo (`docs/spec.md`) ngày 2026-12-02. Không sửa ở đây nữa.**

## Mục tiêu & phạm vi

Thay file Excel đang dùng bằng một website nội bộ, nhẹ, giao diện trực quan cho cả người không làm kỹ thuật, quản lý **server, zone, VLAN/range IP, IP management, đấu nối switch và công suất rack** trong một chỗ.

- Database là nguồn dữ liệu chính; web là nơi xem và sửa; export CSV khi cần.
- Dữ liệu Excel hiện có được chuyển vào một lần lúc đầu (Claude xử lý).
- Không quản lý: domain/DNS, IP của switch, firewall, VIP load balancer, IP K8s ingress.
- Lý do không dùng NetBox/phpIPAM: phpIPAM không gắn được server với đấu nối; NetBox quá phức tạp cho người dùng không kỹ thuật.

## Mô hình dữ liệu

Sáu nhóm đối tượng: vị trí (Site → Building → DC hoặc Hall → Rack → Unit), mạng (zone → VLAN/range), switch (member → lỗ cắm), server (template → port → IP), template và người dùng. DC và Hall là cùng một cấp, phân biệt bằng trường loại.

| Đối tượng | Thuộc tính chính | Ghi chú |
| --- | --- | --- |
| Site | Tên, điện áp (mặc định 230V) | Một site có nhiều building; điện áp dùng để quy đổi W → A |
| Building | Tên | Thuộc một site; gom nhiều DC/Hall |
| DC / Hall | Mã (ví dụ `L03_01`), loại: DC hoặc Hall | Cùng cấp, thuộc một building |
| Rack | Mã (ví dụ `F12`), số U, ngưỡng công suất (mặc định 4500W) | Mã duy nhất trong DC/Hall; ngưỡng sửa được từng rack |
| Unit | Vị trí U trong rack | Thiết bị lưu U bắt đầu + số U chiếm |
| Zone (Block) | Tên (DMZ, …) | Chỉ để nhóm VLAN, không ràng buộc switch. Tab trên web ghi "Block (Zone)" |
| VLAN / Range | CIDR, VLAN (số + tên người dùng đặt, luôn hiển thị `<số>(<tên>)`), dải mẹ, loại (data / mgmt), zone, cụm switch được gắn (có thể chưa gắn hoặc Anycast), mục đích, ticket, ghi chú | Range gắn vào một cụm switch (ví dụ cụm LEAF L03 gồm 6 con) hoặc switch đơn |
| Switch (logic) | Tên (duy nhất), cụm, model, loại (cặp quang / LEAF / management) | Ví dụ `HNI-FSS-AggSW-FNXDCL05-QFX512-05` |
| Member | Số member (0, 1), rack, U | LEAF: 1 member; cặp quang: 2 member |
| Lỗ cắm switch | `{member}/0/{số}`, trạng thái: trống / đã cắm / không dùng | Mặc định 48 lỗ, sửa được; lý do "không dùng" không bắt buộc |
| Template switch | Model, số lỗ mặc định, số member |  |
| Template server | Bộ port data (ví dụ 4×25G, 2×10G), 1 port mgmt, số PSU, công suất PSU, hệ số tải | Ví dụ 4 × 800W × 0.35 = 1120W |
| Server | Serial (khóa duy nhất, bắt buộc), tên (tùy chọn), nhóm, ghi chú, template, rack, U bắt đầu, số U, tag VM, trạng thái thủ công | Không cho sửa công suất riêng |
| Port server | Tên, tốc độ, đấu nối tới lỗ cắm switch | Tiền tố hiển thị `xe-`/`et-` theo tốc độ port server |
| IP | Địa chỉ, range, server, cờ cảnh báo; loại (data / mgmt) lấy theo range | Server có từ 3 IP trở lên; VM host có nhiều IP data; không có ghi chú theo IP |
| Dây nguồn | Số dây đã cắm / số PSU | Không quản lý PDU, không tách feed A/B |

**Hiển thị vị trí:** lưu tách trường, hiển thị theo một trong hai mẫu chuẩn `L03_01.F12.U4(4)` hoặc `L03_01.F12.U4_7`. Tọa độ đấu nối ghép tự động từ DC/Hall, rack, U của member và tên lỗ.

## Quy tắc nghiệp vụ

Quy tắc gốc: **một IP chỉ được gán cho server khi server đang cắm vào switch có range chứa IP đó.** Áp dụng như nhau cho cả hai loại IP: data (bao gồm IP public) và management. Mỗi range tự giữ chỗ network, broadcast và gateway.

| Tình huống | Xử lý |
| --- | --- |
| Gán IP | Hệ thống gợi ý IP trống đầu tiên trong range hợp lệ (trên switch mà server đang cắm), người dùng xác nhận; cho phép cấp N IP một lần |
| Rút dây / sửa đấu nối | Cho phép; IP bị ảnh hưởng vẫn giữ nhưng gắn cờ cảnh báo |
| Gỡ hoặc thu hẹp range | Chặn nếu còn IP đang dùng; phải xóa IP khỏi server trước |
| Chuyển server (nút riêng) | Hộp xác nhận liệt kê IP sẽ bị thu hồi, tự xóa toàn bộ IP (kể cả IP management), ghi lịch sử |
| Cắm vào lỗ "không dùng" hoặc lỗ đã có dây | Chặn |
| Server chồng lấn U trong rack | Chặn |

**Thu hồi server** (một bước, coi như đã tháo khỏi rack):

1. Ghi một bản lịch sử danh sách IP đang có, rồi xóa toàn bộ IP.
2. Gỡ mọi đấu nối data và mgmt; các lỗ switch trở thành trống.
3. Giải phóng U trong rack; không còn tính công suất.
4. Chuyển server sang danh sách **Server thu hồi**. Khôi phục về danh sách hiện hữu được; khi đó server chưa có vị trí, dây và IP, phải khai báo lại. Lịch sử nối tiếp theo serial.

**Sửa template server:** được sửa mọi thứ (port, PSU, công suất, hệ số tải), áp dụng cho tất cả server đang dùng. Trước khi lưu, hệ thống hiện tác động: số server bị ảnh hưởng, số dây sẽ bị gỡ (port bị xóa), rack sẽ vượt ngưỡng. Dây bị gỡ xử lý như rút dây: IP giữ lại và gắn cờ cảnh báo.

**Sửa switch:** chặn mọi thay đổi làm ảnh hưởng lỗ đang có dây (giảm số lỗ, xóa member, xóa switch); phải gỡ dây trước. Trạng thái "không dùng" chỉ đặt được cho lỗ đang trống.

**Trạng thái server**, hiển thị bằng icon trong danh sách:

- Dây nguồn: chưa cắm / thiếu / đủ (theo số PSU) — tự suy ra.
- Dây data: chưa cắm / thiếu / đủ (theo số port template) — tự suy ra.
- IP: chưa có / đã có — tự suy ra.
- Đang chạy, Thu hồi — nhập tay.
- Cảnh báo — tự suy ra khi có IP bị gắn cờ.

**Công suất:** server = số PSU × công suất PSU × hệ số tải (theo template). Rack = tổng các server; dòng điện = W / điện áp của site. Mọi phép tính dùng W; giao diện hiển thị cả kW và A (ví dụ 3.4 kW · 14.8 A). Vượt ngưỡng rack → khung rack phát sáng (glow).

## Màn hình giao diện

Màn hình mở đầu là **Tổng quan**. Có nút chuyển giao diện sáng/tối; chưa cần hỗ trợ điện thoại.

1. **Tổng quan:** số server theo trạng thái; các rack sắp hoặc đã vượt ngưỡng công suất.
2. **DC view (tổng quan rack):** chọn site → building → DC/Hall, các rack hiện thành lưới ô gọn, sắp xếp theo bảng chữ cái, tự xuống dòng. Mỗi ô hiện tên rack, % U đã lắp, kW · A; glow khi vượt ngưỡng. Bấm ô để mở rack. Không quản lý dãy hay hướng đối đầu.
3. **Wide view:** mọi rack trong một DC xếp thành một hàng ngang, sắp xếp theo bảng chữ cái; mỗi rack vẽ theo U, server/switch chiếm đúng số U, thanh công suất, glow khi vượt ngưỡng. Bấm server để mở chi tiết.
4. **Danh sách server:** icon trạng thái, lọc theo zone / rack / trạng thái / tag VM, tìm theo tên, serial hoặc IP, export CSV. Danh sách Server thu hồi riêng, có nút khôi phục về danh sách hiện hữu.
5. **Chi tiết server:** thông tin chung, vị trí, template, port và đấu nối (tọa độ server → switch), IP, lịch sử, nút Chuyển server.
6. **Range / VLAN:** cây dải mẹ → dải con, chỉ 1 cấp (bấm "còn trống" để thấy phần chia tiếp được), lọc theo zone, % đã dùng, nhóm theo vị trí; bấm subnet mở panel bên phải (Thông tin / IP / Thao tác / Sửa); range chưa gắn switch hoặc Anycast chỉ xem, không cấp IP; lưới ô IP (trống / đã dùng / cảnh báo), rê chuột xem server.
7. **Switch:** sơ đồ lỗ cắm theo member (trống / đã cắm / không dùng), số lỗ còn trống.
8. **Quản trị:** template server/switch, site, building, DC/Hall, rack, zone, người dùng, lịch sử toàn hệ thống.

## Người dùng, phân quyền, lịch sử

Khoảng 10 người dùng, tài khoản tạo trực tiếp trên web; mật khẩu băm bằng bcrypt hoặc argon2 (không dùng MD5).

| Vai trò | Được làm gì |
| --- | --- |
| Xem | Tra cứu mọi màn hình, export CSV |
| Vận hành | Thêm/sửa server, đấu nối, dây nguồn, gán/gỡ IP, đổi trạng thái, chuyển server |
| Quản trị | Template, site, khu vực, rack, ngưỡng, switch, zone, VLAN/range, người dùng |

Không phân quyền theo zone hay site. Mọi thao tác ghi lịch sử: ai, lúc nào, đối tượng nào, giá trị cũ → mới.

## Import / Export

**Export:** CSV, mỗi màn hình (server, IP, đấu nối, range, rack) một nút, xuất theo bộ lọc đang áp dụng. File UTF-8 có BOM, dấu phân cách mặc định `;`, chọn được `,`.

**Import:** chỉ một lần lúc chuyển từ Excel sang (Claude xử lý). Dòng có vị trí không khớp mẫu chuẩn (ví dụ `FNX-DCL05-S8-U40`) được giữ giá trị gốc và đưa vào danh sách "cần chuẩn hóa", không đoán. Không có import ghi đè sau đó.

## Kỹ thuật & triển khai

| Hạng mục | Lựa chọn |
| --- | --- |
| Backend | Go, một binary duy nhất |
| Giao diện | Svelte, build tĩnh, nhúng vào binary; giao diện tiếng Việt |
| Database | SQLite (một file) |
| Chạy | K8s, 1 replica, PVC, strategy `Recreate` |
| Truy cập | Qua Traefik ingress; HTTPS (nếu có) do Traefik đảm nhận |
| Backup | CronJob đẩy file SQLite lên S3 hằng ngày, kèm checksum |

## Ngoài phạm vi giai đoạn 1 & câu hỏi mở

**Để sau:** đăng nhập AD/LDAP; trang cảnh báo và số cảnh báo trên Tổng quan; cảnh báo range sắp hết IP, switch sắp hết lỗ; export .xlsx nhiều sheet; lấy công suất thực tế qua Redfish; giao diện điện thoại; IPv6; quản lý VM riêng lẻ.

**Câu hỏi mở:**

- [x] Tiền tố `xe-`/`et-` của lỗ switch hiển thị theo tốc độ port server đang cắm vào — hiểu như vậy đúng chưa?
- [x] Tag VM: chỉ cần IP + ô ghi chú, không quản lý VM như đối tượng riêng?
- [x] Gửi file Excel hiện tại để Claude kiểm tra cấu trúc và làm kịch bản chuyển đổi.
