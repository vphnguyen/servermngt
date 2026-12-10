# Build từ thư mục gốc repo:
#   docker build -f deploy/Dockerfile -t servermngt .

# 1. Build giao diện Svelte → web/dist
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# 2. Build binary Go (pure Go, không CGO), nhúng web/dist
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
# Version hiện trên web: --build-arg VERSION=1.2.0; bỏ trống thì lấy file internal/version/VERSION.
ARG VERSION=
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/vphnguyen/servermngt/internal/version.Version=$VERSION" -o /out/servermngt ./cmd/servermngt

# 3. Image chạy: chỉ có binary, user không phải root (uid 65532)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/servermngt /servermngt
ENV SERVERMNGT_DB=/data/servermngt.db \
    SERVERMNGT_ADDR=:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/servermngt"]
