package db_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/migrations"
)

func open(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestMigrateFreshDBIsIdempotent(t *testing.T) {
	d := open(t)
	ctx := context.Background()

	done, err := d.Migrate(ctx, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(done) < 2 || done[0] != "0001_init" {
		t.Fatalf("lần đầu phải chạy 0001_init trước, được %v", done)
	}

	again, err := d.Migrate(ctx, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("lần hai không được chạy lại migration, được %v", again)
	}
}

// DB do tools/import_xlsx.py tạo: đã có bảng của 0001 nhưng không có schema_migrations.
func TestMigrateLegacyImportedDB(t *testing.T) {
	d := open(t)
	ctx := context.Background()

	schema, err := os.ReadFile("../../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}

	done, err := d.Migrate(ctx, migrations.FS)
	if err != nil {
		t.Fatalf("migrate DB cũ: %v", err)
	}
	for _, v := range done {
		if v == "0001_init" {
			t.Fatal("không được chạy lại 0001_init trên DB đã có schema")
		}
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'sessions'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("phải tạo bảng sessions (n=%d, err=%v)", n, err)
	}
}

func TestPragmas(t *testing.T) {
	d := open(t)
	var fk int
	var mode string
	if err := d.W.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, err=%v", fk, err)
	}
	if err := d.R.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, err=%v", mode, err)
	}
}
