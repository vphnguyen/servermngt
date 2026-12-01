# servermngt

Website nội bộ thay file Excel: quản lý server, rack, switch, đấu nối, range IP, IP và công suất rack.

- Backend: Go 1.22+, `net/http`, SQLite (`modernc.org/sqlite`, không CGO)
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
└── docs/spec.md             # bản export của tài liệu đặc tả
```

## Lệnh

| Lệnh | Mô tả |
|---|---|
| `make dev` | Chạy backend (:8080) + Vite dev server |
| `make test` | Chạy test Go và web |
| `make build` | Build web rồi build `bin/servermngt` |
| `make import XLSX=...` | Nạp file Excel đã chuẩn hóa vào DB |

## Hướng dẫn sử dụng

_Sẽ cập nhật._

## Quy ước

- Không commit bí mật (`.env`, key, chứng chỉ). Dùng `.env.example` làm mẫu.
- Không commit dữ liệu thật: file SQLite (`*.db`) và file Excel nguồn (`*.xlsx`) đã bị `.gitignore` chặn.
- Thay đổi schema = thêm file migration mới, không sửa file cũ.
- Line ending được chuẩn hoá qua `.gitattributes` (LF, riêng script Windows là CRLF).
