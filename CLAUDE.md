# ServerMNGT — Website quản lý Server & IP

Website nội bộ thay file Excel: quản lý server, rack, switch, đấu nối, range IP, IP và công suất rack.
Người dùng phần lớn không làm kỹ thuật → giao diện đơn giản, trực quan, tiếng Việt.
Đặc tả đầy đủ: `docs/spec.md` (bản chính, đã chuyển từ Claude Doc ngày 2026-12-02).
Nhật ký quyết định: `docs/decisions.md` — khi tự chọn cách hiểu đặc tả hoặc đổi thiết kế, thêm một dòng (ngày, nội dung, lý do).
Việc hẹn làm sau: `docs/backlog.md` (ví dụ backup/restore DB lên S3).

## Stack
- Backend: Go (1.27+, do thư viện yêu cầu), `net/http` (ServeMux có pattern), SQLite qua `modernc.org/sqlite` (pure Go, không CGO).
- Frontend: Svelte 5 + Vite, build tĩnh ra `web/dist`, nhúng vào binary bằng `go:embed`.
- Một binary duy nhất. Chạy trên K8s: **1 replica**, PVC, strategy `Recreate`, sau Traefik ingress.
- Backup: lịch trong app đẩy file SQLite (VACUUM INTO + SHA-256) lên S3/MinIO hằng ngày; cấu hình ở Settings → Backup hoặc env `SERVERMNGT_S3_*`; restore từng bản trên web hoặc `servermngt restore -key ...`.

## Lệnh
- Máy dev Windows (Go 1.27+, Node 22+ cài sẵn, không có `make`) — chạy thẳng, không qua Docker:
  - `powershell -ExecutionPolicy Bypass -File scripts\dev.ps1` — backend `go run` (:8080, DB `data/servermngt.db`) + Vite (:5173, sửa giao diện tự cập nhật). Mở http://localhost:5173.
  - `scripts\test.ps1` — go vet + go test + vitest. `scripts\build.ps1` — build web + `bin\servermngt.exe`.
- `make dev` / `make test` / `make build` — tương đương trên Linux/macOS.
- `make import XLSX=...` — nạp Excel đã chuẩn hóa vào DB (`tools/import_xlsx.py`)
- Docker chỉ cần khi đóng gói để deploy: `docker build -f deploy/Dockerfile -t servermngt .`
  (các lệnh `make docker-*` vẫn dùng được trên máy không có Go/Node).
- Version: file `internal/version/VERSION` (mặc định), đặt lúc build bằng `--build-arg VERSION=1.2.0` (Docker) hoặc `-ldflags "-X github.com/vphnguyen/servermngt/internal/version.Version=1.2.0"`. Web hiện ở thanh trên cùng và trang đăng nhập (`GET /api/version`); `servermngt version` in ra.
- Backup tay: `servermngt backup`, liệt kê `servermngt backups`, restore `servermngt restore -key KEY` (dừng app trước).
- Tạo tài khoản: `servermngt adduser -username NAME -role "Quản trị"` (mật khẩu nhập tay hoặc `SERVERMNGT_PASSWORD`). Quên mật khẩu: `servermngt passwd -username NAME`.
- DB thật: `data/servermngt.db` (bị .gitignore). Test dùng `internal/dbtest` (DB tạm + dữ liệu mẫu).

## Cấu trúc
```
cmd/servermngt/        main.go: config, mở DB, migrate, chạy HTTP
internal/db/           mở SQLite (WAL, foreign_keys=ON), migrations nhúng
internal/domain/       QUY TẮC NGHIỆP VỤ (thuần Go, không HTTP, có unit test)
internal/api/          handler JSON /api/..., chỉ gọi domain
internal/auth/         đăng nhập, session cookie, bcrypt, 3 role
internal/audit/        ghi bảng history cho MỌI thao tác ghi
internal/backup/       backup/restore S3 (minio-go), lịch tự động; DB.Hold()/Replace() để thay DB khi đang chạy
internal/xlsx/         template Excel (Server, Range + 14 sheet ở domain.ExtraSheets, Danh mục) + đọc file nhập lại
                       (nghiệp vụ ở domain/importdata.go, importsheets*.go: mỗi dòng gọi hàm ghi bản *sql.Tx trong SAVEPOINT)
migrations/            0001_init.sql = db/schema.sql
web/                   Svelte app
deploy/                Dockerfile, k8s manifests, cronjob backup
tools/                 script import Excel
scripts/               dev.ps1, test.ps1, build.ps1 (chạy trên Windows, không qua Docker)
```

## Mô hình dữ liệu (tóm tắt)
- Vị trí: Site (điện áp, mặc định 230V) → Building → DC/Hall (`L03_01`) → Rack (`F12`, ngưỡng 4500W) → Unit.
- Hiển thị vị trí: `L03_01.F12.U4_7` hoặc `L03_01.F12.U4(4)`; lưu tách trường.
- Switch thuộc cụm (L03, L04, MGMT); model switch ở bảng `switch_models`; switch có member; lỗ cắm `{member}/0/{n}`.
  Tiền tố `xe-`/`et-`/`ge-` hiển thị theo tốc độ port server đang cắm.
- Server: khóa = serial (bắt buộc, có thể là serial tạm `TMP-...`); nhóm; function (`function_name`, migration 0016); ghi chú; model. (Không có cột tên — đã bỏ ở migration 0003.)
- ERD: `docs/erd.md` (Mermaid) + `docs/diagrams/servermngt/erd-servermngt.drawio`; đổi schema thì cập nhật cả hai (skill `/erd` ở `.claude/skills/erd`).
- Model server (bảng `server_models`, `server_model_ports`): port data (số lượng, tốc độ), 1 port mgmt, số U, số PSU, W/PSU, hệ số tải.
- VLAN: số + tên người dùng đặt (bắt buộc), lưu/xuất `<số>(<tên>)`, giao diện hiện nhãn Public/Local/Anycast trước `<số> ( <tên> )` trong cột VLAN, ví dụ `[Public] 204 ( App-Web )`; nhãn DMZ chỉ ở cột Zone.
- Range: CIDR, dải mẹ (cây 1 cấp: dải con không có con), loại Data/Mgmt, zone, gắn với cụm switch | chưa gắn | Anycast | dải mẹ.
- IP chỉ có 2 loại: Data (gồm public) và Mgmt, lấy theo loại range.

## Quy tắc bất biến (phải có test trong internal/domain)
1. Chỉ gán IP cho server khi server đang cắm vào switch thuộc cụm mà range của IP đó gắn vào.
2. Range giữ chỗ network, gateway, broadcast. Range Unlinked/Anycast/Parent không cấp IP.
3. Gán IP: gợi ý IP trống đầu tiên; cho phép cấp N IP một lần.
4. Rút dây / port bị xóa do sửa model: IP giữ lại + gắn cờ cảnh báo.
5. Gỡ/thu hẹp range còn IP đang dùng: CHẶN.
6. Chuyển server: xóa toàn bộ IP (kể cả mgmt), ghi lịch sử.
7. Thu hồi: ghi lịch sử danh sách IP → xóa IP → gỡ mọi dây → giải phóng U, không tính công suất
   → chuyển sang danh sách "Server thu hồi"; khôi phục được (phải khai báo lại vị trí, dây, IP).
8. Sửa model server: cho phép, áp dụng mọi server; hiện tác động trước khi lưu
   (số server, số dây bị gỡ, rack vượt ngưỡng). Chỉ role Quản trị.
9. Sửa switch ảnh hưởng lỗ đang có dây: CHẶN. "Không dùng" chỉ đặt cho lỗ trống.
10. Không cắm 2 dây vào 1 lỗ; không chồng U trong rack.
11. Công suất server = PSU × W × hệ số tải (không sửa riêng từng server). Rack = tổng.
    Tính bằng W; hiển thị kW và A (A = W / điện áp site). Vượt ngưỡng → glow khung rack.
12. Mọi thao tác ghi đều ghi `history` (ai, lúc nào, đối tượng, cũ → mới), trong cùng transaction.

## Quy ước
- UI tiếng Việt, có nút sáng/tối. Chưa cần mobile.
- Role: Xem / Vận hành / Quản trị. Kiểm quyền ở API, không chỉ ở UI.
- Mật khẩu: bcrypt. KHÔNG dùng MD5. Không lưu mật khẩu thiết bị trong DB.
- SQLite: một kết nối ghi, `PRAGMA journal_mode=WAL; foreign_keys=ON; busy_timeout=5000`.
- Thay đổi schema = thêm file migration mới, không sửa file cũ.
- Tiền tệ/đơn vị: W, kW, A; IP dạng chuỗi chuẩn hóa.

## Không làm (giai đoạn 1)
AD/LDAP, IPv6, PDU/feed A/B, Redfish, quản lý VM riêng, export .xlsx nhiều sheet ngoài template, mobile, trang cảnh báo tổng.
Export CSV làm ở trình duyệt (`web/src/lib/csv.js`: BOM, `;` mặc định, theo bộ lọc đang hiện). Xuất Excel "bảng đang hiện" (tab Server): web dựng ô (`web/src/lib/xlsx.js`), `POST /api/export/xlsx` dựng file (`internal/xlsx/table.go`).

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- When graphify-out/graph.json exists, run `graphify query "<question>"` before your first grep, search or source-file read for a codebase question, and put this rule in every subagent prompt that explores code. Read raw files only for lines the graph or an earlier read already located. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. When the answer is under a Markdown heading, `graphify section "<heading>"` prints that section's text, so the .md need not be opened. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
- A committed graphify-out/graph.json is rewritten whole on every build, so a large diff to it in a pull request is expected. Do not flag it as churn or suggest skipping the graph rebuild or its hooks.
