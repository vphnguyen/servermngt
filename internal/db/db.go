// Package db mở SQLite (WAL, foreign_keys=ON) và chạy migration nhúng.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	_ "modernc.org/sqlite" // driver "sqlite", pure Go
)

// DB gồm một kết nối ghi duy nhất (SQLite chỉ có một writer) và một pool đọc.
//
// Lưu ý: W chỉ có 1 kết nối. Không giữ *sql.Rows của W mở trong lúc gọi
// thêm lệnh khác trên W, sẽ bị treo. Đọc thông thường dùng R.
type DB struct {
	W *sql.DB
	R *sql.DB
}

const pragmas = "_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

// Open mở (hoặc tạo) file SQLite tại path.
func Open(path string) (*DB, error) {
	base := "file:" + filepath.ToSlash(path) + "?" + pragmas

	w, err := sql.Open("sqlite", base+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)

	r, err := sql.Open("sqlite", base)
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(max(4, runtime.NumCPU()))

	d := &DB{W: w, R: r}
	if err := w.Ping(); err != nil {
		d.Close()
		return nil, fmt.Errorf("mở DB %s: %w", path, err)
	}
	return d, nil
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

func (d *DB) apply(ctx context.Context, version, body string) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES (?)`, version); err != nil {
		return err
	}
	return tx.Commit()
}
