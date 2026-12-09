# servermngt

Website nội bộ thay file Excel: quản lý server, rack, switch, đấu nối, range IP, IP và công suất rack.

- Backend: Go 1.27+, `net/http`, SQLite (`modernc.org/sqlite`, không CGO)
- Frontend: Svelte 5 + Vite, nhúng vào binary bằng `go:embed`
- Triển khai: một binary, K8s 1 replica + PVC (Helm chart `deploy/servermngt`), backup SQLite lên S3/MinIO hằng ngày

Đặc tả: [`docs/spec.md`](docs/spec.md) · Nhật ký quyết định: [`docs/decisions.md`](docs/decisions.md) · Hướng dẫn cho Claude Code: [`CLAUDE.md`](CLAUDE.md)

## Cấu trúc thư mục

```
servermngt/
├── CLAUDE.md
├── Makefile                 # dev, test, build, import (Linux/macOS)
├── go.mod
├── cmd/servermngt/main.go   # điểm khởi chạy + lệnh CLI (serve, adduser, passwd, backup, restore)
├── internal/
│   ├── domain/              # quy tắc nghiệp vụ, thuần Go, có unit test
│   ├── api/                 # handler JSON /api/...
│   ├── db/                  # mở SQLite, chạy migration
│   ├── auth/                # đăng nhập, bcrypt, 3 role
│   ├── audit/               # ghi lịch sử
│   ├── backup/              # backup/restore S3, lịch tự động
│   └── xlsx/                # template Excel nhập/xuất (Server, Range + 14 sheet khác)
├── migrations/              # schema, mỗi thay đổi một file mới
├── web/                     # Svelte 5 + Vite → build ra web/dist, nhúng vào binary
├── scripts/                 # dev.ps1, test.ps1, build.ps1 (Windows)
├── tools/import_xlsx.py     # script nạp Excel cũ đã chuẩn hóa
├── deploy/
│   ├── Dockerfile           # build đầy đủ (web + Go)
│   ├── Dockerfile.ci        # image cho CI: chỉ copy binary đã build
│   └── servermngt/          # Helm chart (1 pod Recreate, PVC, Traefik ingress, backup S3)
│       └── values/          # values theo từng cluster
└── docs/
    ├── spec.md              # toàn văn đặc tả
    ├── decisions.md         # nhật ký quyết định: ngày, nội dung, lý do
    ├── backlog.md           # việc hẹn làm sau
    ├── erd.md               # ERD (Mermaid) của schema hiện tại
    └── diagrams/servermngt/erd-servermngt.drawio  # ERD sửa được bằng draw.io
```

## Lệnh phát triển

| Lệnh | Mô tả |
|---|---|
| `scripts\dev.ps1` (Windows) / `make dev` | Chạy backend (:8080) + Vite dev server (:5173), sửa giao diện tự cập nhật |
| `scripts\test.ps1` / `make test` | go vet + test Go + test web |
| `scripts\build.ps1` / `make build` | Build web rồi build `bin/servermngt` |
| `make import XLSX=...` | Nạp file Excel đã chuẩn hóa vào DB |

Cần Go 1.27+ và Node 22+. Trên Windows chạy script bằng `powershell -ExecutionPolicy Bypass -File scripts\dev.ps1`.

## Tài khoản

Không có trang đăng ký: tạo tài khoản bằng lệnh `adduser` của binary. Mật khẩu nhập tay 2 lần (tối thiểu 8 ký tự),
hoặc đặt qua biến `SERVERMNGT_PASSWORD` khi không nhập tay được.

Role: `Xem` / `Vận hành` / `Quản trị` (hoặc bí danh `viewer` / `operator` / `admin`).

```sh
# Máy dev
bin/servermngt adduser -username admin -role 'Quản trị'

# Trên K8s: chạy trong pod đang chạy (namespace monitoring)
kubectl -n monitoring exec -it deploy/servermngt -- /servermngt adduser -username admin -role 'Quản trị'
#   hoặc chỉ đích danh pod:
#   kubectl -n monitoring exec -it servermngt-6578556599-jk8df -- /servermngt adduser -username admin -role 'Quản trị'

# Quên mật khẩu: đặt lại (các phiên đang mở của user đó bị đăng xuất)
kubectl -n monitoring exec -it deploy/servermngt -- /servermngt passwd -username admin
```

## Chạy bằng Docker (không cần cài Go/Node)

Đặt file DB vào `data/servermngt.db` (không có thì app tạo mới), rồi từ thư mục gốc repo:

```powershell
# 1. Build image
docker build -f deploy/Dockerfile -t servermngt .

# 2. Tạo tài khoản quản trị đầu tiên
docker run --rm -it -v "${PWD}/data:/data" servermngt adduser -username admin -role admin

# 3. Chạy, mở http://localhost:8080
docker run --rm -p 8080:8080 -v "${PWD}/data:/data" servermngt
```

Khi khởi động, app tự chạy migration còn thiếu. Nên sao lưu DB trước khi lên bản mới.

## Triển khai K8s (Helm)

```sh
cd deploy/servermngt
helm upgrade --install servermngt . -n monitoring \
  -f values/hcm-monitoring-cluster.values.yaml --set image.tag=<short sha>
```

- Image: `harbor.hni-internal-cluster.cloud.fcam.vn/oss/servermngt`, CI build tag theo short SHA và `latest` trên `master`.
- Luôn 1 pod, strategy `Recreate` (SQLite chỉ một tiến trình ghi). PVC giữ lại khi `helm uninstall`.
- `imagePullSecrets`: chỉ khai báo khi namespace có Secret kéo image từ Harbor; khai báo Secret không tồn tại thì Argo CD báo cảnh báo.

## Backup / restore

- Tự động: cấu hình S3/MinIO ở Settings → Backup trên web, hoặc biến `SERVERMNGT_S3_*` (ghi đè cấu hình web).
- Tay: `servermngt backup`, liệt kê `servermngt backups`, khôi phục `servermngt restore -key KEY` (dừng app trước), hoặc khôi phục từng bản trên web.

## Biến môi trường

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `SERVERMNGT_ADDR` | `:8080` | Địa chỉ lắng nghe |
| `SERVERMNGT_DB` | `data/servermngt.db` (`/data/servermngt.db` trong image) | File SQLite |
| `SERVERMNGT_SECURE_COOKIE` | (trống) | Đặt `1` khi chạy sau HTTPS |
| `SERVERMNGT_PASSWORD` | (trống) | Mật khẩu cho `adduser`/`passwd` khi không nhập tay được |
| `SERVERMNGT_S3_ENDPOINT`, `_BUCKET`, `_PREFIX`, `_REGION`, `_USE_SSL`, `_ACCESS_KEY`, `_SECRET_KEY` | (trống) | Backup S3/MinIO |

## Quy ước

- Không commit bí mật (`.env`, key, chứng chỉ, access key S3). Trên K8s để trong Secret (`backup.s3.existingSecret`).
- Không commit dữ liệu thật: file SQLite (`*.db`) và file Excel nguồn (`*.xlsx`) đã bị `.gitignore` chặn.
- Thay đổi schema = thêm file migration mới, không sửa file cũ.
- Line ending được chuẩn hoá qua `.gitattributes` (LF, riêng script Windows là CRLF).
