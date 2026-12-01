// Package dbtest cung cấp DB tạm (đã migrate) và dữ liệu mẫu cho test.
package dbtest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/migrations"
)

// New mở một DB rỗng trong thư mục tạm và chạy toàn bộ migration.
func New(t testing.TB) *db.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Migrate(context.Background(), migrations.FS); err != nil {
		t.Fatal(err)
	}
	return d
}

// Seed nạp dữ liệu mẫu nhỏ:
//   - server 1 "SN-A": 4U tại L03_01.F12.U4, 2/3 port đã cắm, 2 IP (1 có cờ cảnh báo), 2×1600W×0.35
//   - server 2 "TMP-...": serial tạm, 1U tại L03_01.F1.U3, template chưa có thông số PSU
//   - server 3 "SN-OLD": đã thu hồi (không có rack)
//   - switch "LEAF-01" (id 1): cụm L03, 4 port id 1..4 (1, 2 đã cắm; 4 "không dùng") tại L03_01.F12.U40
//   - switch "MGMT-01" (id 2): cụm MGMT, port id 5, 6 trống
//   - range 1 10.0.0.0/24 Data cụm L03; range 2 10.9.0.0/29 Mgmt cụm MGMT;
//     range 3 chưa gắn switch; range 4 cụm L03 nhưng "Không còn dùng"
//   - template port: server 1 có id 1 (port0), 2 (port1), 3 (mgmt); server 2 có id 4 (port0), 5 (mgmt)
func Seed(t testing.TB, d *db.DB) {
	t.Helper()
	if _, err := d.W.Exec(seedSQL); err != nil {
		t.Fatal(err)
	}
}

const seedSQL = `
INSERT INTO sites(id, name) VALUES (1, 'HCM');
INSERT INTO buildings(id, site_id, name) VALUES (1, 1, 'B1');
INSERT INTO rooms(id, building_id, code, kind) VALUES (1, 1, 'L03_01', 'DC');
INSERT INTO racks(id, room_id, code) VALUES (1, 1, 'F1'), (2, 1, 'F12');

INSERT INTO switch_clusters(id, name) VALUES (1, 'L03');
INSERT INTO switch_templates(id, name, ports, u_height) VALUES (1, 'QFX-4', 4, 1);
INSERT INTO switches(id, name, name_is_temp, cluster_id, template_id, kind) VALUES (1, 'LEAF-01', 0, 1, 1, 'LEAF');
INSERT INTO switch_members(id, switch_id, member_no, rack_id, u_start, u_height) VALUES (1, 1, 0, 2, 40, 1);
INSERT INTO switch_ports(id, member_id, port_no, unusable) VALUES (1, 1, 0, 0), (2, 1, 1, 0), (3, 1, 2, 0), (4, 1, 3, 1);

INSERT INTO server_templates(id, name, u_height, psu_count, psu_watt, load_factor) VALUES
  (1, 'HLS-2P-4U', 4, 2, 1600, 0.35),
  (2, 'NO-POWER-1U', 1, NULL, NULL, NULL);
INSERT INTO server_template_ports(id, template_id, name, kind, speed) VALUES
  (1, 1, 'port0', 'Data', '25G'), (2, 1, 'port1', 'Data', '25G'), (3, 1, 'mgmt', 'Mgmt', '1G'),
  (4, 2, 'port0', 'Data', '10G'), (5, 2, 'mgmt', 'Mgmt', '1G');
INSERT INTO servers(id, serial, serial_is_temp, name, group_name, template_id, rack_id, u_start) VALUES
  (1, 'SN-A', 0, 'srv-a', 'HLS 1', 1, 2, 4),
  (2, 'TMP-L03_01.F1.U3', 1, NULL, 'HLS 1', 2, 1, 3),
  (3, 'SN-OLD', 0, 'srv-old', NULL, 1, NULL, NULL);
INSERT INTO connections(server_id, template_port_id, switch_port_id) VALUES (1, 1, 1), (1, 2, 2);

INSERT INTO switch_clusters(id, name) VALUES (2, 'MGMT');
INSERT INTO switches(id, name, name_is_temp, cluster_id, template_id, kind) VALUES (2, 'MGMT-01', 1, 2, 1, 'Management');
INSERT INTO switch_members(id, switch_id, member_no, rack_id, u_start, u_height) VALUES (2, 2, 0, 2, 38, 1);
INSERT INTO switch_ports(id, member_id, port_no, unusable) VALUES (5, 2, 0, 0), (6, 2, 1, 0);

INSERT INTO zones(id, name) VALUES (1, 'Z1');
INSERT INTO ip_ranges(id, cidr, kind, zone_id, link, cluster_id, gateway, status) VALUES
  (1, '10.0.0.0/24', 'Data', 1, 'Cluster', 1, '10.0.0.1', 'Đang dùng'),
  (2, '10.9.0.0/29', 'Mgmt', NULL, 'Cluster', 2, '10.9.0.1', 'Đang dùng'),
  (3, '10.1.0.0/29', 'Data', NULL, 'Unlinked', NULL, '10.1.0.1', 'Đang dùng'),
  (4, '10.2.0.0/29', 'Data', NULL, 'Cluster', 1, '10.2.0.1', 'Không còn dùng');
INSERT INTO ips(address, range_id, server_id, warning) VALUES ('10.0.0.10', 1, 1, NULL), ('10.0.0.11', 1, 1, 'Rút dây');
`
