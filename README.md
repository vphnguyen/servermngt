# servermngt

Website nội bộ thay file Excel: quản lý server, rack, switch, đấu nối, range IP, IP và công suất rack.

- Backend: Go 1.27+, `net/http`, SQLite (`modernc.org/sqlite`, không CGO)
- Frontend: Svelte 5 + Vite, nhúng vào binary bằng `go:embed`
- Triển khai: một binary, K8s 1 replica + PVC, backup SQLite lên S3 hằng ngày

Đặc tả: [`docs/spec.md`](docs/spec.md) · Hướng dẫn cho Claude Code: [`CLAUDE.md`](CLAUDE.md)

## Cấu trúc thư mục

```
servermngt/
├── CLAUDE.md
├── Makefile                 # dev, test, build, import
├── go.mod
├── cmd/servermngt/main.go   # điểm khởi chạy
├── internal/
│   ├── domain/              # quy tắc nghiệp vụ, thuần Go, có unit test
│   ├── api/                 # handler JSON /api/...
│   ├── db/                  # mở SQLite, chạy migration
│   ├── auth/                # đăng nhập, bcrypt, 3 role
│   ├── audit/               # ghi lịch sử
│   └── export/              # CSV
├── migrations/0001_init.sql # schema ban đầu
├── web/                     # Svelte 5 + Vite → build ra web/dist, nhúng vào binary
├── tools/import_xlsx.py     # script import Excel
├── deploy/
│   ├── Dockerfile
│   └── k8s/                 # deployment (1 replica, Recreate), pvc, service,
│                            # IngressRoute Traefik, cronjob backup S3
└── docs/
    ├── spec.md              # toàn văn đặc tả (export từ Claude Doc)
    ├── decisions.md         # nhật ký quyết định: ngày, nội dung, lý do
    ├── erd.md               # ERD (Mermaid) của schema hiện tại
    └── diagrams/servermngt/erd-servermngt.drawio  # ERD sửa được bằng draw.io
```

## Lệnh

| Lệnh | Mô tả |
|---|---|
| `scripts\dev.ps1` (Windows) / `make dev` | Chạy backend (:8080) + Vite dev server (:5173), sửa giao diện tự cập nhật |
| `scripts\test.ps1` / `make test` | Chạy test Go và web |
| `scripts\build.ps1` / `make build` | Build web rồi build `bin/servermngt` |
| `make import XLSX=...` | Nạp file Excel đã chuẩn hóa vào DB |

Cần Go 1.27+ và Node 22+. Trên Windows chạy script bằng `powershell -ExecutionPolicy Bypass -File scripts\dev.ps1`.

## Chạy bằng Docker (không cần cài Go/Node)

Đặt file DB vào `data/servermngt.db`, rồi từ thư mục gốc repo:

```powershell
# 1. Build image
docker build -f deploy/Dockerfile -t servermngt .

# 2. Tạo tài khoản quản trị đầu tiên (nhập mật khẩu 2 lần, tối thiểu 8 ký tự)
docker run --rm -it -v "${PWD}/data:/data" servermngt adduser -username admin -role admin

#    Quên mật khẩu? Đặt lại (các phiên đang mở của user đó bị đăng xuất):
#    docker run --rm -it -v "${PWD}/data:/data" servermngt passwd -username admin

# 3. Chạy, mở http://localhost:8080
docker run --rm -p 8080:8080 -v "${PWD}/data:/data" servermngt
```

Lần chạy đầu, app tự thêm bảng `schema_migrations` và `sessions` vào DB. Nên sao lưu DB trước.

Role khi tạo tài khoản: `viewer` (Xem), `operator` (Vận hành), `admin` (Quản trị).

Biến môi trường:

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `SERVERMNGT_ADDR` | `:8080` | Địa chỉ lắng nghe |
| `SERVERMNGT_DB` | `data/servermngt.db` (`/data/servermngt.db` trong image) | File SQLite |
| `SERVERMNGT_SECURE_COOKIE` | (trống) | Đặt `1` khi chạy sau HTTPS |
| `SERVERMNGT_PASSWORD` | (trống) | Mật khẩu cho `adduser`/`passwd` khi không nhập tay được |

Chạy test trong container:

```powershell
docker run --rm -v "${PWD}:/src" -w /src golang:1.27-alpine go test ./...
docker run --rm -v "${PWD}/web:/web" -v servermngt-node-modules:/web/node_modules -w /web node:22-alpine sh -c "npm ci && npm test"
```

## Quy ước

- Không commit bí mật (`.env`, key, chứng chỉ). Dùng `.env.example` làm mẫu.
- Không commit dữ liệu thật: file SQLite (`*.db`) và file Excel nguồn (`*.xlsx`) đã bị `.gitignore` chặn.
- Thay đổi schema = thêm file migration mới, không sửa file cũ.
- Line ending được chuẩn hoá qua `.gitattributes` (LF, riêng script Windows là CRLF).
