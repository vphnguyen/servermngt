// Package db mở SQLite (WAL, foreign_keys=ON) và chạy migration nhúng.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	_ "modernc.org/sqlite" // driver "sqlite", pure Go
)

// DB gồm một kết nối ghi duy nhất (SQLite chỉ có một writer) và một pool đọc.
//
// Lưu ý: W chỉ có 1 kết nối. Không giữ *sql.Rows của W mở trong lúc gọi
// thêm lệnh khác trên W, sẽ bị treo. Đọc thông thường dùng R.
//
// Restore thay file DB khi app đang chạy: mọi request giữ Hold() trong lúc chạy,
// Replace() chờ các request đó xong rồi mới đóng/mở lại W và R.
type DB struct {
	W    *sql.DB
	R    *sql.DB
	Path string // file SQLite

	gate sync.RWMutex
}

const pragmas = "_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

// Open mở (hoặc tạo) file SQLite tại path.
func Open(path string) (*DB, error) {
	w, r, err := openPools(path)
	if err != nil {
		return nil, err
	}
	return &DB{W: w, R: r, Path: path}, nil
}

func openPools(path string) (w, r *sql.DB, err error) {
	base := "file:" + filepath.ToSlash(path) + "?" + pragmas

	w, err = sql.Open("sqlite", base+"&_txlock=immediate")
	if err != nil {
		return nil, nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)

	r, err = sql.Open("sqlite", base)
	if err != nil {
		w.Close()
		return nil, nil, err
	}
	r.SetMaxOpenConns(max(4, runtime.NumCPU()))

	if err := w.Ping(); err != nil {
		r.Close()
		w.Close()
		return nil, nil, fmt.Errorf("mở DB %s: %w", path, err)
	}
	return w, r, nil
}

// Hold giữ DB không bị thay (Replace) trong lúc dùng. Gọi hàm trả về để nhả.
func (d *DB) Hold() (release func()) {
	d.gate.RLock()
	return d.gate.RUnlock
}

// Replace thay file DB bằng newFile (đã kiểm tra) khi app đang chạy:
// chờ mọi Hold() nhả, đóng W/R, đổi tên file hiện tại thành keepAs (giữ lại để cứu),
// xóa -wal/-shm, đưa newFile vào chỗ, mở lại. Lỗi khi mở lại → trả file cũ về.
// Không được gọi trong lúc đang giữ Hold().
func (d *DB) Replace(newFile, keepAs string) error {
	d.gate.Lock()
	defer d.gate.Unlock()

	// Checkpoint để file chính đầy đủ trước khi giữ lại bản cũ.
	_, _ = d.W.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	_ = d.Close() // lỗi đóng (hiếm) sẽ lộ ra ở bước đổi tên file bên dưới
	reopen := func() error {
		w, r, err := openPools(d.Path)
		if err != nil {
			return err
		}
		d.W, d.R = w, r
		return nil
	}
	if err := os.Rename(d.Path, keepAs); err != nil {
		_ = reopen()
		return fmt.Errorf("giữ lại DB hiện tại: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(d.Path + suffix)
	}
	if err := os.Rename(newFile, d.Path); err != nil {
		_ = os.Rename(keepAs, d.Path)
		_ = reopen()
		return fmt.Errorf("đưa bản restore vào chỗ: %w", err)
	}
	if err := reopen(); err != nil {
		_ = os.Remove(d.Path)
		for _, suffix := range []string{"-wal", "-shm"} {
			_ = os.Remove(d.Path + suffix)
		}
		_ = os.Rename(keepAs, d.Path)
		if err2 := reopen(); err2 != nil {
			return fmt.Errorf("mở bản restore lỗi (%v) và mở lại DB cũ cũng lỗi: %w", err, err2)
		}
		return fmt.Errorf("mở bản restore: %w (đã trả lại DB cũ)", err)
	}
	return nil
}

// Close đóng cả hai pool.
func (d *DB) Close() error {
	errR := d.R.Close()
	errW := d.W.Close()
	if errW != nil {
		return errW
	}
	return errR
}

// Migrate chạy các file *.sql chưa áp dụng theo thứ tự tên, mỗi file trong một
// transaction. Trả về danh sách version vừa áp dụng.
//
// DB tạo bởi tools/import_xlsx.py đã có schema 0001 nhưng chưa có bảng
// schema_migrations: trường hợp này 0001_init được đánh dấu là đã chạy.
func (d *DB) Migrate(ctx context.Context, migrations fs.FS) ([]string, error) {
	if _, err := d.W.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`); err != nil {
		return nil, fmt.Errorf("tạo schema_migrations: %w", err)
	}

	applied, err := d.appliedVersions(ctx)
	if err != nil {
		return nil, err
	}

	if len(applied) == 0 {
		var n int
		if err := d.W.QueryRowContext(ctx,
			`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'sites'`).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			if _, err := d.W.ExecContext(ctx,
				`INSERT INTO schema_migrations(version) VALUES ('0001_init')`); err != nil {
				return nil, err
			}
			applied["0001_init"] = true
		}
	}

	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)

	var done []string
	for _, name := range names {
		version := strings.TrimSuffix(name, ".sql")
		if applied[version] {
			continue
		}
		body, err := fs.ReadFile(migrations, name)
		if err != nil {
			return done, err
		}
		if err := d.apply(ctx, version, string(body)); err != nil {
			return done, fmt.Errorf("migration %s: %w", name, err)
		}
		done = append(done, version)
	}
	return done, nil
}

func (d *DB) appliedVersions(ctx context.Context) (map[string]bool, error) {
	rows, err := d.W.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	applied := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, rows.Err()
}

// noFKMarker: migration dựng lại bảng (CREATE mới → copy → DROP cũ → RENAME) phải tắt
// foreign_keys, nếu không DROP TABLE sẽ kích hoạt ON DELETE CASCADE và xóa dữ liệu bảng con.
// Ràng buộc được kiểm tra lại bằng PRAGMA foreign_key_check trước khi commit.
const noFKMarker = "-- migrate:no-foreign-keys"

func (d *DB) apply(ctx context.Context, version, body string) error {
	noFK := strings.HasPrefix(strings.TrimSpace(body), noFKMarker)

	conn, err := d.W.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if noFK {
		// PRAGMA foreign_keys không đổi được bên trong transaction.
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
			return err
		}
		defer conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	if noFK {
		rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
		if err != nil {
			return err
		}
		bad := rows.Next()
		rows.Close()
		if bad {
			return fmt.Errorf("vi phạm khóa ngoại sau migration, đã hủy")
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES (?)`, version); err != nil {
		return err
	}
	return tx.Commit()
}
