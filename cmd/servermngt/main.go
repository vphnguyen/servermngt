// Command servermngt chạy website quản lý Server & IP.
//
//	servermngt [serve] [-addr :8080] [-db data/servermngt.db] [-secure-cookie]
//	servermngt adduser -username NAME -role "Quản trị" [-db ...]
//	servermngt passwd -username NAME [-db ...]
//	servermngt backup [-db ...]                  backup lên S3 ngay (dùng cấu hình trong DB hoặc SERVERMNGT_S3_*)
//	servermngt backups [-db ...]                 liệt kê bản backup trên S3
//	servermngt restore -key KEY [-db ...]        restore một bản (DỪNG app trước khi chạy)
//	servermngt version                           in version đang chạy
//
// Biến môi trường: SERVERMNGT_ADDR, SERVERMNGT_DB, SERVERMNGT_SECURE_COOKIE=1,
// SERVERMNGT_PASSWORD (cho adduser/passwd, khi không nhập tay được),
// SERVERMNGT_S3_ENDPOINT, _BUCKET, _PREFIX, _REGION, _ACCESS_KEY, _SECRET_KEY, _USE_SSL (ghi đè cấu hình backup).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/vphnguyen/servermngt/internal/api"
	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/backup"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/ping"
	"github.com/vphnguyen/servermngt/internal/version"
	"github.com/vphnguyen/servermngt/migrations"
	"github.com/vphnguyen/servermngt/web"
)

const defaultDB = "data/servermngt.db"

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = runServe(args)
	case "adduser":
		err = runAddUser(args)
	case "passwd":
		err = runPasswd(args)
	case "backup", "backups", "restore":
		err = runBackup(cmd, args)
	case "version":
		fmt.Println("servermngt", version.Get())
	default:
		err = fmt.Errorf("lệnh không hợp lệ %q (dùng: serve | adduser | passwd | backup | backups | restore | version)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Lỗi:", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func openDB(ctx context.Context, path string, log *slog.Logger) (*db.DB, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		log.Warn("chưa có file DB, sẽ tạo DB rỗng", "db", path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	d, err := db.Open(path)
	if err != nil {
		return nil, err
	}
	applied, err := d.Migrate(ctx, migrations.FS)
	if err != nil {
		d.Close()
		return nil, err
	}
	for _, v := range applied {
		log.Info("đã áp dụng migration", "version", v)
	}
	return d, nil
}

func runServe(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fl.String("addr", env("SERVERMNGT_ADDR", ":8080"), "địa chỉ lắng nghe")
	dbPath := fl.String("db", env("SERVERMNGT_DB", defaultDB), "đường dẫn file SQLite")
	secure := fl.Bool("secure-cookie", env("SERVERMNGT_SECURE_COOKIE", "") == "1", "đặt cờ Secure cho cookie (khi chạy sau HTTPS)")
	if err := fl.Parse(args); err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d, err := openDB(ctx, *dbPath, log)
	if err != nil {
		return err
	}
	defer d.Close()

	var nUsers int
	if err := d.R.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&nUsers); err != nil {
		return err
	}
	if nUsers == 0 {
		log.Warn(`chưa có người dùng nào, tạo tài khoản: servermngt adduser -username admin -role "Quản trị"`)
	}

	mux := http.NewServeMux()
	bk := &backup.Service{DB: d, Migrations: migrations.FS, Log: log}
	go bk.RunScheduler(ctx)
	pg := &ping.Service{DB: d, Log: log}
	go pg.RunScheduler(ctx)
	(&api.API{DB: d, Auth: auth.NewService(d), SecureCookie: *secure, Log: log, Backup: bk, Ping: pg}).Register(mux)
	mux.Handle("/", web.Handler())

	srv := &http.Server{
		Addr:              *addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("servermngt đang chạy", "version", version.Get(), "addr", *addr, "db", *dbPath)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("đang dừng...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func runAddUser(args []string) error {
	fl := flag.NewFlagSet("adduser", flag.ContinueOnError)
	dbPath := fl.String("db", env("SERVERMNGT_DB", defaultDB), "đường dẫn file SQLite")
	username := fl.String("username", "", "tên đăng nhập")
	roleStr := fl.String("role", "", `role: "Xem" | "Vận hành" | "Quản trị" (hoặc viewer | operator | admin)`)
	if err := fl.Parse(args); err != nil {
		return err
	}
	role, ok := auth.ParseRole(*roleStr)
	if *username == "" || !ok {
		fl.Usage()
		return errors.New("cần -username và -role hợp lệ")
	}

	password := os.Getenv("SERVERMNGT_PASSWORD")
	if password == "" {
		var err error
		if password, err = readPassword(); err != nil {
			return err
		}
	}

	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	d, err := openDB(ctx, *dbPath, log)
	if err != nil {
		return err
	}
	defer d.Close()

	u, err := auth.NewService(d).CreateUser(ctx, audit.Actor{Name: "cli"}, *username, password, role)
	if err != nil {
		return err
	}
	fmt.Printf("Đã tạo người dùng %q (role %s)\n", u.Username, u.Role)
	return nil
}

func runPasswd(args []string) error {
	fl := flag.NewFlagSet("passwd", flag.ContinueOnError)
	dbPath := fl.String("db", env("SERVERMNGT_DB", defaultDB), "đường dẫn file SQLite")
	username := fl.String("username", "", "tên đăng nhập cần đặt lại mật khẩu")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *username == "" {
		fl.Usage()
		return errors.New("cần -username")
	}

	password := os.Getenv("SERVERMNGT_PASSWORD")
	if password == "" {
		var err error
		if password, err = readPassword(); err != nil {
			return err
		}
	}

	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	d, err := openDB(ctx, *dbPath, log)
	if err != nil {
		return err
	}
	defer d.Close()

	u, err := auth.NewService(d).SetPassword(ctx, audit.Actor{Name: "cli"}, *username, password)
	if err != nil {
		return err
	}
	fmt.Printf("Đã đặt lại mật khẩu cho %q (role %s); các phiên cũ đã bị đăng xuất\n", u.Username, u.Role)
	return nil
}

func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("không đọc được mật khẩu (dùng terminal, hoặc đặt SERVERMNGT_PASSWORD)")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Mật khẩu: ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Nhập lại: ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("hai lần nhập mật khẩu không khớp")
	}
	return string(p1), nil
}

// runBackup: backup | backups | restore từ dòng lệnh (CronJob, hoặc khi app không lên được).
func runBackup(cmd string, args []string) error {
	fl := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dbPath := fl.String("db", env("SERVERMNGT_DB", defaultDB), "đường dẫn file SQLite")
	key := fl.String("key", "", "restore: tên bản backup trên S3 (xem bằng lệnh backups)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	d, err := openDB(ctx, *dbPath, log)
	if err != nil {
		return err
	}
	defer d.Close()
	svc := &backup.Service{DB: d, Migrations: migrations.FS, Log: log}
	actor := audit.Actor{Name: "cli"}
	switch cmd {
	case "backup":
		info, err := svc.Backup(ctx, actor, backup.KindCLI)
		if err != nil {
			return err
		}
		fmt.Printf("Đã backup: %s (%d byte, sha256 %s)\n", info.Key, info.Size, info.SHA256)
	case "backups":
		list, err := svc.List(ctx)
		if err != nil {
			return err
		}
		for _, b := range list {
			fmt.Printf("%s  %-13s %10d  %s\n", b.At, backup.KindLabel(b.Kind), b.Size, b.Key)
		}
	case "restore":
		if *key == "" {
			fl.Usage()
			return errors.New("cần -key (xem danh sách bằng: servermngt backups)")
		}
		res, err := svc.Restore(ctx, actor, *key)
		if err != nil {
			return err
		}
		fmt.Printf("Đã restore %s\nBản backup DB trước restore: %s\nFile DB cũ giữ tại: %s\n", res.Key, res.PreRestoreKey, res.KeptFile)
	}
	return nil
}
