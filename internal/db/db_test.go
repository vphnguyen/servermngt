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

// 0003 dựng lại bảng servers: dây và IP (bảng con, ON DELETE CASCADE) không được mất;
// tên server chuyển vào ghi chú; khóa ngoại được bật lại sau migration.
func TestMigrate0003KeepsData(t *testing.T) {
	d := open(t)
	ctx := context.Background()

	schema, err := os.ReadFile("../../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(string(schema) + `
INSERT INTO sites(id, name) VALUES (1, 'S');
INSERT INTO buildings(id, site_id, name) VALUES (1, 1, 'B');
INSERT INTO rooms(id, building_id, code, kind) VALUES (1, 1, 'L03_01', 'DC');
INSERT INTO racks(id, room_id, code) VALUES (1, 1, 'F1');
INSERT INTO switch_clusters(id, name) VALUES (1, 'L03');
INSERT INTO switch_templates(id, name) VALUES (1, 'QFX');
INSERT INTO switches(id, name, cluster_id, template_id, kind) VALUES (1, 'LEAF', 1, 1, 'LEAF');
INSERT INTO switch_members(id, switch_id, member_no, rack_id, u_start) VALUES (1, 1, 0, 1, 40);
INSERT INTO switch_ports(id, member_id, port_no) VALUES (1, 1, 0), (2, 1, 1);
INSERT INTO server_templates(id, name, u_height) VALUES (1, 'M', 2);
INSERT INTO server_template_ports(id, template_id, name, kind, speed) VALUES (1, 1, 'port0', 'Data', '25G'), (2, 1, 'mgmt', 'Mgmt', '1G');
INSERT INTO servers(id, serial, name, note, template_id, rack_id, u_start) VALUES
  (1, 'A', 'host-a', NULL, 1, 1, 3), (2, 'B', 'host-b', 'ghi chú cũ', 1, 1, 5), (3, 'C', NULL, 'chỉ ghi chú', 1, 1, 7);
INSERT INTO connections(server_id, template_port_id, switch_port_id) VALUES (1, 1, 1), (2, 1, 2);
INSERT INTO ip_ranges(id, cidr, kind, link, cluster_id) VALUES (1, '10.0.0.0/24', 'Data', 'Cluster', 1);
INSERT INTO ips(address, range_id, server_id) VALUES ('10.0.0.5', 1, 1);
`); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	count := func(q string) int {
		var n int
		if err := d.R.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM connections`); n != 2 {
		t.Fatalf("mất dây sau migration: còn %d/2", n)
	}
	if n := count(`SELECT count(*) FROM ips`); n != 1 {
		t.Fatalf("mất IP sau migration: còn %d/1", n)
	}
	if n := count(`SELECT count(*) FROM server_model_ports WHERE model_id = 1`); n != 2 {
		t.Fatalf("server_model_ports sai: %d", n)
	}
	if n := count(`SELECT count(*) FROM pragma_table_info('servers') WHERE name IN ('name', 'template_id')`); n != 0 {
		t.Fatal("servers vẫn còn cột name/template_id")
	}

	notes := map[string]string{}
	rows, _ := d.R.Query(`SELECT serial, coalesce(note, '') FROM servers`)
	for rows.Next() {
		var s, n string
		rows.Scan(&s, &n)
		notes[s] = n
	}
	rows.Close()
	if notes["A"] != "Tên: host-a" || notes["B"] != "Tên: host-b\nghi chú cũ" || notes["C"] != "chỉ ghi chú" {
		t.Fatalf("chuyển tên vào ghi chú sai: %q", notes)
	}

	var fk int
	if err := d.W.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys phải bật lại sau migration: %d %v", fk, err)
	}
	if _, err := d.W.Exec(`INSERT INTO connections(server_id, model_port_id, switch_port_id) VALUES (999, 1, 1)`); err == nil {
		t.Fatal("khóa ngoại connections → servers phải còn hiệu lực")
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
