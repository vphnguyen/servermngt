package domain_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

var importer = audit.Actor{Name: "test"}

func rowFor(t *testing.T, res domain.ImportResult, sheet string, row int) domain.ImportRowResult {
	t.Helper()
	for _, r := range res.Rows {
		if r.Sheet == sheet && r.Row == row {
			return r
		}
	}
	t.Fatalf("không có kết quả cho %s dòng %d: %+v", sheet, row, res.Rows)
	return domain.ImportRowResult{}
}

func hasErr(r domain.ImportRowResult, sub string) bool {
	for _, e := range r.Errors {
		if strings.Contains(e, sub) {
			return true
		}
	}
	return false
}

func TestImportServersCreateUpdateAndRules(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	data := domain.ImportData{Servers: []domain.ImportServer{
		// Thêm mới hợp lệ: F12 U10, model 4U → U10–13 (server 1 ở U4–7, switch ở U38, U40).
		{Row: 2, Serial: "SN-NEW", Model: "hls-2p-4u", Group: "HLS 2", Function: "web", Room: "L03_01", Rack: "F12", U: "10"},
		// Cập nhật nhóm + xóa ghi chú (đang trống → không đổi ghi chú).
		{Row: 3, Serial: "sn-a", Group: "HLS 9", Note: "-"},
		// Không đổi: giữ đúng vị trí, ô trống.
		{Row: 4, Serial: "TMP-L03_01.F1.U3", Room: "L03_01", Rack: "F1", U: "3"},
		// Chồng U với SN-A (U4–7) và với dòng 2 (U10–13).
		{Row: 5, Serial: "SN-OVER", Model: "HLS-2P-4U", Room: "L03_01", Rack: "F12", U: "7"},
		{Row: 6, Serial: "SN-OVER2", Model: "HLS-2P-4U", Room: "L03_01", Rack: "F12", U: "12"},
		// Chuyển vị trí: không làm qua import.
		{Row: 7, Serial: "SN-A2", Model: "HLS-2P-4U", Room: "L03_01", Rack: "F12", U: "40"},
		// Trùng serial trong file.
		{Row: 8, Serial: "SN-NEW"},
		// Thiếu vị trí, model lạ.
		{Row: 9, Serial: "SN-BAD", Model: "KHONG-CO"},
		// Vượt nóc rack 42U.
		{Row: 10, Serial: "SN-TOP", Model: "HLS-2P-4U", Room: "L03_01", Rack: "F1", U: "40"},
	}}

	data.AllowUpdate = true
	res, err := domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Server", 2); r.Action != domain.ImportCreate {
		t.Errorf("dòng 2: %+v", r)
	}
	if r := rowFor(t, res, "Server", 3); r.Action != domain.ImportUpdate || len(r.Changes) != 1 {
		t.Errorf("dòng 3 phải cập nhật đúng 1 trường (nhóm): %+v", r)
	}
	if r := rowFor(t, res, "Server", 5); !hasErr(r, "chồng lên SN-A") {
		t.Errorf("dòng 5 phải báo chồng U: %+v", r)
	}
	if r := rowFor(t, res, "Server", 6); !hasErr(r, "chồng lên SN-NEW") {
		t.Errorf("dòng 6 phải báo chồng U với server thêm ở dòng trước: %+v", r)
	}
	if r := rowFor(t, res, "Server", 7); !hasErr(r, "U40") {
		t.Errorf("dòng 7 (serial mới, U40 chồng switch) phải lỗi: %+v", r)
	}
	if r := rowFor(t, res, "Server", 8); !hasErr(r, "trùng với dòng 2") {
		t.Errorf("dòng 8: %+v", r)
	}
	if r := rowFor(t, res, "Server", 9); !hasErr(r, "KHONG-CO") || !hasErr(r, "DC/Hall, Rack") {
		t.Errorf("dòng 9: %+v", r)
	}
	if r := rowFor(t, res, "Server", 10); !hasErr(r, "vượt quá 42U") {
		t.Errorf("dòng 10: %+v", r)
	}
	if res.Servers.Unchanged != 1 || res.Servers.Created != 1 || res.Servers.Updated != 1 {
		t.Errorf("tổng kết sai: %+v", res.Servers)
	}
	// Xem trước không ghi gì.
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-NEW'`); n != 0 {
		t.Fatal("preview đã ghi DB")
	}
	// Còn lỗi → không lưu gì (tất cả hoặc không).
	if _, err := domain.ApplyImport(ctx, d, importer, data); !isRule(err) {
		t.Fatalf("phải chặn khi còn dòng lỗi, err = %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-NEW'`); n != 0 {
		t.Fatal("đã ghi một phần dù có lỗi")
	}

	// Không tick "Cho phép cập nhật": dòng 3 (SN-A đã có, đổi nhóm) là lỗi.
	ok := domain.ImportData{Servers: data.Servers[:3]}
	res, err = domain.PreviewImport(ctx, d, importer, ok)
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Server", 3); !hasErr(r, "Cho phép cập nhật") {
		t.Errorf("không tick: dòng 3 phải lỗi trùng serial: %+v", r)
	}
	ok.AllowUpdate = true
	res, err = domain.ApplyImport(ctx, d, importer, ok)
	if err != nil || !res.Saved {
		t.Fatalf("lưu: %v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-NEW' AND rack_id = 2 AND u_start = 10 AND group_name = 'HLS 2' AND function_name = 'web'`); n != 1 {
		t.Error("chưa thêm SN-NEW đúng vị trí")
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-A' AND group_name = 'HLS 9'`); n != 1 {
		t.Error("chưa cập nhật nhóm SN-A")
	}
	// Quy tắc 12: mỗi thay đổi có lịch sử, cộng một dòng tổng kết import.
	if n := count(t, d, `SELECT count(*) FROM history WHERE action LIKE '%import Excel%' AND object_type <> 'import'`); n != 2 {
		t.Errorf("lịch sử theo đối tượng = %d, muốn 2", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'import'`); n != 1 {
		t.Errorf("thiếu dòng lịch sử tổng kết import")
	}
	// Nhập lại y nguyên → không có thay đổi → báo lỗi, không ghi lịch sử thừa.
	if _, err := domain.ApplyImport(ctx, d, importer, ok); !isRule(err) {
		t.Errorf("nhập lại file không đổi phải báo không có thay đổi, err = %v", err)
	}
}

func TestImportServerMoveRestoreNeedAllowUpdate(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	data := domain.ImportData{Servers: []domain.ImportServer{
		{Row: 2, Serial: "SN-A", Room: "L03_01", Rack: "F12", U: "20"},   // chuyển vị trí (U20–23)
		{Row: 3, Serial: "SN-OLD", Room: "L03_01", Rack: "F12", U: "30"}, // khôi phục (U30–33)
		{Row: 4, Serial: "SN-A", Model: "NO-POWER-1U"},                   // trùng serial (dòng 2)
		{Row: 5, Serial: "TMP-L03_01.F1.U3", Model: "HLS-2P-4U"},         // đổi model
		{Row: 6, Serial: "SN-OLD2", Room: "L03_01", Rack: "F12"},         // thiếu U
	}}
	res, err := domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []int{2, 3} {
		if r := rowFor(t, res, "Server", row); !hasErr(r, "Cho phép cập nhật") {
			t.Errorf("không tick: dòng %d phải lỗi: %+v", row, r)
		}
	}
	if r := rowFor(t, res, "Server", 4); !hasErr(r, "trùng với dòng 2") {
		t.Errorf("dòng 4: %+v", r)
	}
	if r := rowFor(t, res, "Server", 5); !hasErr(r, "Đổi model") {
		t.Errorf("dòng 5: %+v", r)
	}
	if r := rowFor(t, res, "Server", 6); !hasErr(r, "cần đủ DC/Hall, Rack và U") {
		t.Errorf("dòng 6: %+v", r)
	}

	// Tick: chuyển SN-A (quy tắc 6: xóa mọi IP, gỡ mọi dây) và khôi phục SN-OLD.
	ok := domain.ImportData{Servers: data.Servers[:2], AllowUpdate: true}
	res, err = domain.ApplyImport(ctx, d, importer, ok)
	if err != nil || !res.Saved || res.Servers.Updated != 2 {
		t.Fatalf("lưu: %v %+v", err, res)
	}
	if r := rowFor(t, res, "Server", 2); !strings.Contains(strings.Join(r.Changes, " "), "Xóa 2 IP") {
		t.Errorf("dòng 2 phải báo xóa IP: %+v", r)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-A' AND rack_id = 2 AND u_start = 20`); n != 1 {
		t.Error("chưa chuyển SN-A")
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE server_id = 1`) + count(t, d, `SELECT count(*) FROM connections WHERE server_id = 1`); n != 0 {
		t.Errorf("chuyển server phải xóa IP và dây, còn %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'SN-OLD' AND rack_id = 2 AND u_start = 30 AND manual_status IS NULL`); n != 1 {
		t.Error("chưa khôi phục SN-OLD")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE action IN ('Chuyển server', 'Khôi phục server')`); n != 2 {
		t.Errorf("lịch sử chuyển / khôi phục = %d, muốn 2", n)
	}
}

func TestImportRenameAtSameLocation(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	// Serial mới, trùng đúng vị trí server TMP-L03_01.F1.U3 → đổi serial server đó.
	data := domain.ImportData{Servers: []domain.ImportServer{
		{Row: 2, Serial: "SN-REAL", Room: "L03_01", Rack: "F1", U: "3", Group: "HLS 5"},
		{Row: 3, Serial: "SN-X", Model: "HLS-2P-4U", Room: "L03_01", Rack: "F12", U: "4"}, // trùng vị trí SN-A, khác model
	}}
	res, err := domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Server", 2); !hasErr(r, "Cho phép cập nhật") || !hasErr(r, "TMP-L03_01.F1.U3 → SN-REAL") {
		t.Errorf("không tick: dòng 2 phải lỗi trùng vị trí: %+v", r)
	}
	data.AllowUpdate = true
	res, err = domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Server", 3); r.Action != domain.ImportUpdate {
		t.Errorf("dòng 3 (cùng model HLS-2P-4U với SN-A) phải đổi serial: %+v", r)
	}

	ok := domain.ImportData{Servers: data.Servers[:1], AllowUpdate: true}
	res, err = domain.ApplyImport(ctx, d, importer, ok)
	if err != nil || res.Servers.Updated != 1 {
		t.Fatalf("lưu: %v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 2 AND serial = 'SN-REAL' AND serial_is_temp = 0 AND group_name = 'HLS 5'`); n != 1 {
		t.Error("chưa đổi serial server ở L03_01.F1.U3")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_id = 2 AND action = 'Đổi serial (import Excel)'`); n != 1 {
		t.Error("thiếu lịch sử đổi serial")
	}

	// Trùng vị trí nhưng khác model → lỗi kể cả khi tick.
	res, err = domain.PreviewImport(ctx, d, importer, domain.ImportData{AllowUpdate: true, Servers: []domain.ImportServer{
		{Row: 2, Serial: "SN-Y", Model: "NO-POWER-1U", Room: "L03_01", Rack: "F12", U: "4"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Server", 2); !hasErr(r, "khác model") {
		t.Errorf("khác model phải lỗi: %+v", r)
	}
}

func TestImportRanges(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	data := domain.ImportData{Ranges: []domain.ImportRange{
		// Dải con xếp trước dải mẹ trong file: vẫn phải nhận ra dải mẹ (xử lý range lớn trước).
		{Row: 2, CIDR: "172.16.1.0/25", Kind: "Data", Link: "L03", VLAN: "100", Gateway: "172.16.1.1"},
		// Master Subnet không cần VLAN, zone tự do (zone mới được tạo).
		{Row: 3, CIDR: "172.16.0.0/16", Kind: "Data", Link: "Dải mẹ", Zone: "Z-MOI"},
		// Range 1 đang có 2 IP: không đổi loại / cách gắn.
		{Row: 4, CIDR: "10.0.0.0/24", Kind: "Mgmt", Link: "Chưa gắn"},
		// Range 3 chưa có IP: đổi được, sửa VLAN.
		{Row: 5, CIDR: "10.1.0.5/29", Link: "mgmt", VLAN: "vlan-900(public)"},
		{Row: 6, CIDR: "300.1.0.0/24", Kind: "Data", Link: "L03"},
		{Row: 7, CIDR: "172.17.0.0/24", Kind: "Data", Link: "CUM-LA"},
		{Row: 8, CIDR: "172.18.0.0/24", Kind: "Data", Link: "L03", Gateway: "10.0.0.1"},
		{Row: 9, CIDR: "172.19.0.0/24", Kind: "Data", Link: "L03", VLAN: "100", Parent: "172.16.0.0/16"},
		// VLAN: chưa có trong danh mục / zone khác zone của VLAN / Anycast có VLAN / thiếu VLAN / chữ không đọc được.
		{Row: 10, CIDR: "172.20.0.0/24", Kind: "Data", Link: "L03", VLAN: "555"},
		{Row: 11, CIDR: "172.21.0.0/24", Kind: "Data", Link: "L03", VLAN: "100", Zone: "Khác"},
		{Row: 12, CIDR: "172.22.0.0/24", Kind: "Data", Link: "Anycast", VLAN: "100"},
		{Row: 13, CIDR: "172.23.0.0/24", Kind: "Data", Link: "L03"},
		{Row: 14, CIDR: "172.24.0.0/24", Kind: "Data", Link: "L03", VLAN: "V-abc"},
	}}
	res, err := domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	if r := rowFor(t, res, "Range", 2); r.Action != domain.ImportCreate || !strings.Contains(strings.Join(r.Changes, " "), "172.16.0.0/16") {
		t.Errorf("dòng 2 phải tạo với dải mẹ tự chọn 172.16.0.0/16: %+v", r)
	}
	if r := rowFor(t, res, "Range", 4); !hasErr(r, "không đổi loại") || !hasErr(r, "không đổi Gắn với") {
		t.Errorf("dòng 4: %+v", r)
	}
	if r := rowFor(t, res, "Range", 5); r.Action != domain.ImportUpdate || r.Key != "10.1.0.0/29" {
		t.Errorf("dòng 5 phải khớp range 10.1.0.0/29 và cập nhật: %+v", r)
	}
	for row, sub := range map[int]string{6: "CIDR không hợp lệ", 7: "CUM-LA", 8: "nằm ngoài", 9: "không chứa",
		10: "VLAN 555 chưa có", 11: "Zone lấy theo VLAN", 12: "Anycast không có VLAN", 13: "Chọn VLAN", 14: "không hợp lệ"} {
		if r := rowFor(t, res, "Range", row); !hasErr(r, sub) {
			t.Errorf("dòng %d phải có lỗi %q: %+v", row, sub, r)
		}
	}
	// Gateway trùng IP đang cấp cho server.
	gw, err := domain.PreviewImport(ctx, d, importer, domain.ImportData{Ranges: []domain.ImportRange{{Row: 2, CIDR: "10.0.0.0/24", Gateway: "10.0.0.10"}}})
	if err != nil || !hasErr(rowFor(t, gw, "Range", 2), "đang được cấp") {
		t.Errorf("gateway trùng IP đang cấp phải lỗi: %v %+v", err, gw.Rows)
	}
	if len(res.ZonesNew) != 1 || res.ZonesNew[0] != "Z-MOI" {
		t.Errorf("zone mới: %v", res.ZonesNew)
	}

	res, err = domain.ApplyImport(ctx, d, importer, domain.ImportData{Ranges: []domain.ImportRange{data.Ranges[0], data.Ranges[1], data.Ranges[3]}})
	if err != nil {
		t.Fatalf("%v %+v", err, res.Rows)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges c JOIN ip_ranges p ON p.id = c.parent_id
		WHERE c.cidr = '172.16.1.0/25' AND p.cidr = '172.16.0.0/16' AND c.link = 'Cluster' AND c.cluster_id = 1`); n != 1 {
		t.Error("range con chưa đúng dải mẹ / cụm")
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE id = 3 AND link = 'Cluster' AND cluster_id = 2 AND vlan_id = 2 AND zone_id IS NULL`); n != 1 {
		t.Error("range 3 chưa được cập nhật")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type IN ('range', 'zone')`); n != 4 {
		t.Errorf("lịch sử range/zone = %d, muốn 4", n)
	}
}

func TestHistoryAndOverview(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.ApplyImport(ctx, d, importer, domain.ImportData{AllowUpdate: true, Servers: []domain.ImportServer{
		{Row: 2, Serial: "SN-A", Group: "G-X"},
	}}); err != nil {
		t.Fatal(err)
	}
	page, err := domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"server"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ObjectLabel != "SN-A" {
		t.Fatalf("lịch sử server: %+v", page.Items)
	}
	// Chọn nhiều loại / người làm: khớp một trong các giá trị.
	page, err = domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"server", "vlan"}, Actors: []string{importer.Name, "khác"}})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("lọc nhiều loại: %v %+v", err, page.Items)
	}
	page, err = domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"server"}, Actors: []string{"khác"}})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("lọc người làm khác: %v %+v", err, page.Items)
	}
	page, err = domain.ListHistory(ctx, d.R, domain.HistoryFilter{Query: "g-x"})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("tìm theo nội dung: %v %+v", err, page.Items)
	}
	page, err = domain.ListHistory(ctx, d.R, domain.HistoryFilter{Limit: 1})
	if err != nil || len(page.Items) != 1 || page.NextBeforeID == 0 {
		t.Fatalf("phân trang: %v %+v", err, page)
	}

	ov, err := domain.GetOverview(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	s := ov.Servers
	if s.Total != 3 || s.Installed != 2 || s.Retired != 1 || s.IPWarning != 1 || s.TempSerial != 1 || s.NoIP != 1 || s.MissingPower != 1 {
		t.Errorf("thống kê server sai: %+v", s)
	}
	if ov.Racks.Total != 2 || len(ov.Recent) == 0 {
		t.Errorf("thống kê rack / lịch sử gần đây sai: %+v %d", ov.Racks, len(ov.Recent))
	}
}

// Thêm subnet con trước, dải mẹ sau: subnet con phải tự chuyển vào làm con của dải mẹ mới
// (dải mẹ luôn là range nhỏ nhất chứa nó).
func TestImportRangeAdoptsChildren(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	apply := func(rows ...domain.ImportRange) domain.ImportResult {
		t.Helper()
		res, err := domain.ApplyImport(ctx, d, importer, domain.ImportData{Ranges: rows})
		if err != nil {
			t.Fatalf("%v %+v", err, res.Rows)
		}
		return res
	}
	parentOf := func(cidr string) string {
		t.Helper()
		var p sql.NullString
		if err := d.R.QueryRowContext(ctx, `SELECT p.cidr FROM ip_ranges c LEFT JOIN ip_ranges p ON p.id = c.parent_id WHERE c.cidr = ?`, cidr).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p.String
	}
	apply(domain.ImportRange{Row: 2, CIDR: "172.16.1.0/25", Kind: "Data", Link: "L03", VLAN: "100"})
	apply(domain.ImportRange{Row: 2, CIDR: "172.16.9.0/24", Kind: "Data", Link: "L03", VLAN: "100"})
	if p := parentOf("172.16.1.0/25"); p != "" {
		t.Fatalf("chưa có dải mẹ: %q", p)
	}
	// Dải mẹ rộng nhận cả hai.
	res := apply(domain.ImportRange{Row: 2, CIDR: "172.16.0.0/16", Kind: "Data", Link: "Dải mẹ"})
	if r := rowFor(t, res, "Range", 2); !strings.Contains(strings.Join(r.Changes, " "), "Nhận làm con") {
		t.Errorf("phải báo nhận con: %+v", r)
	}
	for _, c := range []string{"172.16.1.0/25", "172.16.9.0/24"} {
		if p := parentOf(c); p != "172.16.0.0/16" {
			t.Errorf("%s: dải mẹ = %q, muốn 172.16.0.0/16", c, p)
		}
	}
	// Dải mẹ hẹp hơn chen giữa: chỉ lấy 172.16.1.0/25, rồi tự nằm dưới /16.
	apply(domain.ImportRange{Row: 2, CIDR: "172.16.0.0/20", Kind: "Data", Link: "Dải mẹ"})
	if p := parentOf("172.16.0.0/20"); p != "172.16.0.0/16" {
		t.Errorf("/20: dải mẹ = %q", p)
	}
	for _, c := range []string{"172.16.1.0/25", "172.16.9.0/24"} {
		if p := parentOf(c); p != "172.16.0.0/20" {
			t.Errorf("%s: dải mẹ = %q, muốn 172.16.0.0/20", c, p)
		}
	}
	// Dải rộng hơn thêm sau cùng: chỉ nhận /16 (con trực tiếp), không lấy cháu.
	apply(domain.ImportRange{Row: 2, CIDR: "172.16.0.0/12", Kind: "Data", Link: "Dải mẹ"})
	if p := parentOf("172.16.0.0/16"); p != "172.16.0.0/12" {
		t.Errorf("/16: dải mẹ = %q", p)
	}
	if p := parentOf("172.16.0.0/20"); p != "172.16.0.0/16" {
		t.Errorf("/20 không được đổi dải mẹ: %q", p)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'range' AND action LIKE 'Sửa range%'`); n != 5 {
		t.Errorf("lịch sử sửa dải mẹ = %d, muốn 5", n)
	}
}
