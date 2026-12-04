// Package web nhúng giao diện Svelte đã build (web/dist) vào binary.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// dist luôn có ít nhất dist/.gitkeep để go:embed không lỗi khi chưa build web.
//
//go:embed all:dist
var dist embed.FS

const notBuilt = `<!doctype html><html lang="vi"><meta charset="utf-8"><title>ServerMNGT</title>
<body style="font-family:system-ui;padding:2rem">
<h1>Chưa build giao diện</h1>
<p>Chạy <code>make build</code> (hoặc build Docker image) để nhúng giao diện vào binary.
Khi phát triển, dùng <code>make dev</code> rồi mở Vite dev server.</p>`

// Handler phục vụ file tĩnh; đường dẫn không tồn tại trả về index.html (SPA).
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(notBuilt))
		})
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" || p == "index.html" || strings.HasPrefix(p, ".") {
			serveIndex(w, r, sub)
			return
		}
		if st, err := fs.Stat(sub, p); err != nil || st.IsDir() {
			serveIndex(w, r, sub)
			return
		}
		if strings.HasPrefix(p, "assets/") {
			// Vite gắn hash vào tên file trong assets/ nên cache lâu được.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, sub fs.FS) {
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, sub, "index.html")
}
