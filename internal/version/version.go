// Package version cho biết version của bản build đang chạy.
//
// Version mặc định là nội dung file VERSION (nhúng vào binary). Đặt version khi build:
//
//	docker build -f deploy/Dockerfile --build-arg VERSION=1.2.0 -t servermngt .
//	go build -ldflags "-X github.com/vphnguyen/servermngt/internal/version.Version=1.2.0" ./cmd/servermngt
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var file string

// Version ghi đè lúc build bằng -ldflags -X; để trống thì lấy file VERSION.
var Version = ""

// Get trả version đang chạy, ví dụ "1.0.0".
func Get() string {
	if v := strings.TrimSpace(Version); v != "" {
		return v
	}
	return strings.TrimSpace(file)
}
