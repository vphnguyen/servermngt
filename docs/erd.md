# ERD — mô hình dữ liệu ServerMNGT

Sinh từ schema SQLite sau toàn bộ migration (`migrations/0001` … `0016`), 2026-12-04.
Bản vẽ sửa được bằng draw.io: [`docs/diagrams/servermngt/erd-servermngt.drawio`](diagrams/servermngt/erd-servermngt.drawio) (2 trang).

Ký hiệu: **PK** khóa chính, **FK** khóa ngoại, "NULL được" = cột không bắt buộc.
`||` bắt buộc đúng 1, `|o` 0 hoặc 1, `o{` 0..N. Bảng nền xám trên bản draw.io là bảng tham chiếu, chi tiết ở trang kia.

## 1. Vị trí, server, switch, đấu nối

- Vị trí theo bậc **Site → Building → DC/Hall (rooms) → Rack**; server và switch member đặt vào rack theo U.
- `servers.rack_id` NULL = server đã thu hồi (quy tắc 7). Công suất tính từ `server_models` (PSU × W × hệ số tải).
- `connections` là một dây: port của model server → lỗ switch. `switch_port_id` UNIQUE: một lỗ chỉ một dây (quy tắc 10).
- Cụm switch (`switch_clusters`) gắn vị trí ở một bậc bất kỳ (site / building / DC-Hall).

```mermaid
erDiagram
  sites {
    int id PK
    text name
    real voltage_v
    int is_default
  }
  buildings {
    int id PK
    int site_id FK
    text name
    int is_default
    text address "NULL được"
    text description "NULL được; hiển thị Tên (Mô tả)"
  }
  rooms {
    int id PK
    int building_id FK
    text code
    text kind
  }
  racks {
    int id PK
    int room_id FK
    text code
    int u_count
    real power_limit_w
  }
  servers {
    int id PK
    text serial
    int serial_is_temp
    text group_name "NULL được"
    text note "NULL được"
    int model_id FK
    int rack_id FK "NULL được"
    int u_start "NULL được"
    int is_vm_host
    int power_cables
    text manual_status "NULL được"
    text created_at
    text function_name "NULL được"
  }
  connections {
    int id PK
    int server_id FK
    int model_port_id FK
    int switch_port_id FK
  }
  server_models {
    int id PK
    text name
    text description "NULL được"
    text color "NULL được: #rrggbb, màu ở Rack view"
    int u_height
    int psu_count "NULL được"
    real psu_watt "NULL được"
    real load_factor "NULL được"
  }
  server_model_ports {
    int id PK
    int model_id FK
    text name
    text kind
    text speed
    text port_type "NULL được, chọn từ switch_models"
    text color "NULL được: màu dây ở Rack view"
  }
  switch_clusters {
    int id PK
    text name
    text note "NULL được"
    int site_id FK "NULL được"
    int building_id FK "NULL được"
    int room_id FK "NULL được"
  }
  switches {
    int id PK
    text name
    int name_is_temp
    int cluster_id FK "NULL được"
    int model_id FK
  }
  switch_members {
    int id PK
    int switch_id FK
    int member_no
    int rack_id FK
    int u_start
    int u_height
  }
  switch_ports {
    int id PK
    int member_id FK
    int port_no
    int unusable
    text unusable_reason "NULL được"
  }
  switch_models {
    int id PK
    text name
    text port_type "NULL được: Quang, Đồng..."
    text color "NULL được: màu ở Rack view"
    int ports
    int port_rows "mặc định 2"
    int member_count
    int u_height
  }
  sites ||--o{ buildings : "site_id"
  buildings ||--o{ rooms : "building_id"
  rooms ||--o{ racks : "room_id"
  racks |o--o{ servers : "rack_id"
  server_models ||--o{ servers : "model_id"
  switch_ports ||--o| connections : "switch_port_id"
  server_model_ports ||--o{ connections : "model_port_id"
  servers ||--o{ connections : "server_id"
  server_models ||--o{ server_model_ports : "model_id"
  rooms |o--o{ switch_clusters : "room_id"
  buildings |o--o{ switch_clusters : "building_id"
  sites |o--o{ switch_clusters : "site_id"
  switch_models ||--o{ switches : "model_id"
  switch_clusters |o--o{ switches : "cluster_id"
  racks ||--o{ switch_members : "rack_id"
  switches ||--o{ switch_members : "switch_id"
  switch_members ||--o{ switch_ports : "member_id"
```

## 2. IP, VLAN, zone và hệ thống

- `ip_ranges` là cây (`parent_id`); `link` = gắn cụm switch / chưa gắn / Anycast / dải mẹ. Loại Data/Mgmt ở `kind`.
- `ips.server_id` NULL = IP chưa gán server (đặt trước, reserved…). `warning` = cờ cảnh báo khi rút dây (quy tắc 4).
- `history` ghi mọi thao tác ghi (quy tắc 12); `object_type` + `object_id` trỏ tới đối tượng bất kỳ nên không có FK.
- `app_settings` (khóa–giá trị, ví dụ cấu hình backup) và `pending_issues` (việc cần chuẩn hóa sau import) đứng riêng.

```mermaid
erDiagram
  zones {
    int id PK
    text name
    int is_dmz
    text note "NULL được"
  }
  vlans {
    int id PK
    int vlan_no
    text name "tên VLAN, bắt buộc (0022)"
    int is_public
    int is_local
    int zone_id FK "NULL được"
    text note "NULL được"
    text label "NULL được"
  }
  switch_clusters {
    int id PK
    text name
  }
  ip_ranges {
    int id PK
    text cidr
    int parent_id FK "NULL được"
    text vlan_name "NULL được"
    text kind
    int zone_id FK "NULL được"
    text link
    int cluster_id FK "NULL được"
    text gateway "NULL được"
    text status "NULL được"
    text purpose "NULL được"
    text ticket "NULL được"
    text note "NULL được"
    int vlan_id FK "NULL được"
    text created_on "NULL được"
  }
  ips {
    int id PK
    text address
    int range_id FK
    int server_id FK "NULL được"
    text status
    text mac "NULL được"
    text owner "NULL được"
    text hostname "NULL được"
    text note "NULL được"
    text warning "NULL được"
  }
  servers {
    int id PK
    text serial
  }
  users {
    int id PK
    text username
    text password_hash
    text role
    int disabled
    text created_at "NULL được"
    text last_login_at "NULL được"
  }
  sessions {
    text token_hash PK
    int user_id FK
    text created_at
    text expires_at
  }
  history {
    int id PK
    text at
    int user_id FK "NULL được"
    text actor
    text object_type
    int object_id "NULL được"
    text action
    text old_value "NULL được"
    text new_value "NULL được"
  }
  app_settings {
    text key PK
    text value
  }
  pending_issues {
    int id PK
    text kind
    text target
    text detail
    text todo "NULL được"
    text resolved_at "NULL được"
    text resolved_by "NULL được"
  }
  zones |o--o{ vlans : "zone_id"
  vlans |o--o{ ip_ranges : "vlan_id"
  switch_clusters |o--o{ ip_ranges : "cluster_id"
  zones |o--o{ ip_ranges : "zone_id"
  ip_ranges |o--o{ ip_ranges : "parent_id"
  servers |o--o{ ips : "server_id"
  ip_ranges ||--o{ ips : "range_id"
  users ||--o{ sessions : "user_id"
  users |o--o{ history : "user_id"
```

## Cập nhật

Khi thêm migration đổi bảng/cột: cập nhật cả hai sơ đồ (draw.io và Mermaid ở trên).
