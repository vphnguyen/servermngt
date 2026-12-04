# Cần Go 1.27+, Node 22+. Máy không có Go/Node: dùng các lệnh docker-* bên dưới.
DB    ?= data/servermngt.db
IMAGE ?= servermngt

GO_DOCKER   = docker run --rm -v "$(CURDIR):/src" -v servermngt-gomod:/go/pkg/mod -v servermngt-gocache:/root/.cache/go-build -w /src golang:1.27-alpine
NODE_DOCKER = docker run --rm -v "$(CURDIR)/web:/web" -v servermngt-node-modules:/web/node_modules -w /web node:22-alpine

.PHONY: dev test build import docker-test docker-build docker-run docker-adduser docker-passwd

## dev: backend :8080 + Vite dev server :5173 (proxy /api → :8080)
dev:
	cd web && npm install
	(cd web && npm run dev) & go run ./cmd/servermngt -db $(DB); kill %1

## test: test Go + test web
test:
	go test ./...
	cd web && npm test

## build: build web rồi build binary bin/servermngt
build:
	cd web && npm ci && npm run build
	CGO_ENABLED=0 go build -trimpath -o bin/servermngt ./cmd/servermngt

## import: nạp Excel đã chuẩn hóa vào DB MỚI (file DB chưa tồn tại). Cần python3 + openpyxl.
import:
	@test -n "$(XLSX)" || (echo 'Dùng: make import XLSX=file.xlsx [DB=data/servermngt.db]' && exit 1)
	@test ! -e "$(DB)" || (echo "$(DB) đã tồn tại; xóa/đổi tên trước khi import" && exit 1)
	python3 tools/import_xlsx.py "$(XLSX)" migrations/0001_init.sql "$(DB)"

## docker-test: chạy toàn bộ test trong container
docker-test:
	$(GO_DOCKER) go test ./...
	$(NODE_DOCKER) sh -c "npm ci --no-audit --no-fund && npm test"

## docker-build: build image chạy
docker-build:
	docker build -f deploy/Dockerfile -t $(IMAGE) .

## docker-run: chạy image với DB trong ./data, mở http://localhost:8080
docker-run:
	docker run --rm -p 8080:8080 -v "$(CURDIR)/data:/data" $(IMAGE)

## docker-adduser: tạo người dùng, ví dụ: make docker-adduser NAME=admin ROLE=admin
docker-adduser:
	docker run --rm -it -v "$(CURDIR)/data:/data" $(IMAGE) adduser -username "$(NAME)" -role "$(ROLE)"

## docker-passwd: đặt lại mật khẩu, ví dụ: make docker-passwd NAME=admin
docker-passwd:
	docker run --rm -it -v "$(CURDIR)/data:/data" $(IMAGE) passwd -username "$(NAME)"
