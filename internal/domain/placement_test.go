package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

var op = audit.Actor{Name: "test"}

func blocked(imp domain.PlaceImpact, sub string) bool {
	for _, b := range imp.Blocks {
		if strings.Contains(b, sub) {
			return true
		}
	}
	return false
}

// Quy tắc 6: chuyển server xóa toàn bộ IP (kể cả mgmt), gỡ dây, ghi lịch sử; quy tắc 10: không chồng U.
func TestMoveServer(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	// SN-A (4U, F12 U4) → F12 U38 chồng switch MGMT-01 (U38) và vượt nóc? U38–41 ≤ 42, chồng U38 và U40.
	imp, err := domain.PreviewMoveServer(ctx, d, op, 1, domain.Placement{RackID: 2, UStart: 38})
	if err != nil {
		t.Fatal(err)
	}
	if !blocked(imp, "MGMT-01") || !blocked(imp, "LEAF-01") {
		t.Errorf("phải chặn chồng U với switch: %+v", imp.Blocks)
	}
	if _, err := domain.MoveServer(ctx, d, op, 1, domain.Placement{RackID: 2, UStart: 38}); !isRule(err) {
		t.Fatalf("lưu khi bị chặn: err = %v", err)
	}
	imp, _ = domain.PreviewMoveServer(ctx, d, op, 1, domain.Placement{RackID: 2, UStart: 4})
	if !blocked(imp, "trùng vị trí hiện tại") {
		t.Errorf("vị trí cũ: %+v", imp.Blocks)
	}
	imp, _ = domain.PreviewMoveServer(ctx, d, op, 1, domain.Placement{RackID: 1, UStart: 40})
	if !blocked(imp, "vượt quá 42U") {
		t.Errorf("vượt nóc: %+v", imp.Blocks)
	}
	// Chồng lên chính nó (dời 1U trong cùng rack) phải được phép.
	imp, err = domain.PreviewMoveServer(ctx, d, op, 1, domain.Placement{RackID: 2, UStart: 5})
	if err != nil || len(imp.Blocks) != 0 {
		t.Fatalf("dời trong rack: %v %+v", err, imp.Blocks)
	}
	if len(imp.IPsDeleted) != 2 || len(imp.CablesRemoved) != 2 || imp.From != "L03_01.F12.U4_7" || imp.To != "L03_01.F12.U5_8" {
		t.Errorf("tác động: %+v", imp)
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE server_id = 1`); n != 2 {
		t.Fatal("xem trước đã xóa IP")
	}
	if _, err := domain.MoveServer(ctx, d, op, 1, domain.Placement{RackID: 1, UStart: 10}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 1 AND rack_id = 1 AND u_start = 10`); n != 1 {
		t.Error("chưa đổi vị trí")
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE server_id = 1`) + count(t, d, `SELECT count(*) FROM connections WHERE server_id = 1`); n != 0 {
		t.Error("còn IP hoặc dây sau khi chuyển")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_id = 1 AND action = 'Chuyển server' AND old_value LIKE '%10.0.0.11%'`); n != 1 {
		t.Error("lịch sử chuyển phải ghi danh sách IP cũ")
	}
	// Server thu hồi không chuyển được.
	if _, err := domain.PreviewMoveServer(ctx, d, op, 3, domain.Placement{RackID: 1, UStart: 20}); !isRule(err) {
		t.Errorf("chuyển server thu hồi: %v", err)
	}
}

// Quy tắc 7: khôi phục server thu hồi về danh sách hiện hữu, khai báo lại vị trí.
func TestRestoreServer(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.PreviewRestoreServer(ctx, d, op, 1, domain.Placement{RackID: 1, UStart: 20}); !isRule(err) {
		t.Errorf("khôi phục server đang chạy: %v", err)
	}
	imp, err := domain.PreviewRestoreServer(ctx, d, op, 3, domain.Placement{RackID: 1, UStart: 1})
	if err != nil || !blocked(imp, "TMP-L03_01.F1.U3") {
		t.Errorf("chồng U khi khôi phục: %v %+v", err, imp.Blocks)
	}
	if _, err := domain.RestoreServer(ctx, d, op, 3, domain.Placement{RackID: 1, UStart: 20}); err != nil {
		t.Fatal(err)
	}
	s, err := domain.GetServer(ctx, d.R, 3)
	if err != nil || s.Retired || s.Location != "L03_01.F1.U20_23" {
		t.Fatalf("sau khôi phục: %v %+v", err, s.ServerRow)
	}
}

func TestCreateServer(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.CreateServer(ctx, d, op, domain.ServerCreate{Serial: "sn-a", ModelID: 2, Placement: domain.Placement{RackID: 1, UStart: 30}}); !isRule(err) ||
		!strings.Contains(err.Error(), "SN-A") {
		t.Errorf("trùng serial (không phân biệt hoa thường): %v", err)
	}
	if _, err := domain.CreateServer(ctx, d, op, domain.ServerCreate{Serial: "X", ModelID: 99, Placement: domain.Placement{RackID: 1, UStart: 30}}); !isRule(err) {
		t.Errorf("model lạ: %v", err)
	}
	imp, err := domain.CreateServer(ctx, d, op, domain.ServerCreate{Serial: " TMP-moi ", ModelID: 1, Group: "G", Placement: domain.Placement{RackID: 1, UStart: 30}})
	if err != nil || imp.ServerID == 0 || imp.To != "L03_01.F1.U30_33" {
		t.Fatalf("%v %+v", err, imp)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE serial = 'TMP-moi' AND serial_is_temp = 1 AND group_name = 'G'`); n != 1 {
		t.Error("chưa lưu đúng server mới")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'server' AND action = 'Thêm server'`); n != 1 {
		t.Error("thiếu lịch sử")
	}
}

// Quy tắc 9: "Không dùng" chỉ đặt cho lỗ trống.
func TestSetPortUnusable(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if err := domain.SetPortUnusable(ctx, d, op, 1, 1, domain.PortUnusableRequest{Unusable: true}); !isRule(err) {
		t.Errorf("lỗ đang cắm dây: %v", err)
	}
	if err := domain.SetPortUnusable(ctx, d, op, 2, 1, domain.PortUnusableRequest{Unusable: true}); err != domain.ErrNotFound {
		t.Errorf("lỗ không thuộc switch: %v", err)
	}
	if err := domain.SetPortUnusable(ctx, d, op, 1, 3, domain.PortUnusableRequest{Unusable: true, Reason: "hỏng"}); err != nil {
		t.Fatal(err)
	}
	if err := domain.SetPortUnusable(ctx, d, op, 1, 4, domain.PortUnusableRequest{Unusable: false}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_ports WHERE (id = 3 AND unusable = 1 AND unusable_reason = 'hỏng') OR (id = 4 AND unusable = 0)`); n != 2 {
		t.Error("chưa lưu trạng thái lỗ")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'switch'`); n != 2 {
		t.Errorf("lịch sử switch = %d", n)
	}
}

func TestZones(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	id, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: " DMZ-Zone-7 ", DMZ: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: "dmz-zone-7"}); !isRule(err) {
		t.Errorf("trùng tên: %v", err)
	}
	if err := domain.UpdateZone(ctx, d, op, id, domain.ZoneSave{Name: "DMZ-Zone-7", DMZ: true, Note: "edge"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(`INSERT INTO vlans(id, vlan_no, name, zone_id) VALUES (3, 10, 'v10', ?); UPDATE ip_ranges SET zone_id = ?, vlan_id = 3 WHERE id = 3`, id, id); err != nil {
		t.Fatal(err)
	}
	zs, err := domain.ListZones(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	var z domain.ZoneRow
	for _, x := range zs {
		if x.ID == id {
			z = x
		}
	}
	if !z.DMZ || z.Ranges != 1 || len(z.VLANs) != 1 || z.VLANs[0] != "10(v10)" {
		t.Errorf("zone: %+v", z)
	}
	ranges, _ := domain.ListRanges(ctx, d.R)
	for _, r := range ranges {
		if r.ID == 3 && (!r.ZoneDMZ || r.VLAN == nil || *r.VLAN != "10(v10) | DMZ") {
			t.Errorf("range chưa mang cờ zone: %+v", r)
		}
	}
	if err := domain.DeleteZone(ctx, d, op, id); !isRule(err) {
		t.Errorf("xóa zone còn range: %v", err)
	}
	if _, err := d.W.Exec(`UPDATE ip_ranges SET zone_id = NULL, vlan_id = NULL WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if err := domain.DeleteZone(ctx, d, op, id); !isRule(err) {
		t.Errorf("xóa zone còn VLAN: %v", err)
	}
	if _, err := d.W.Exec(`DELETE FROM vlans WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if err := domain.DeleteZone(ctx, d, op, id); err != nil {
		t.Fatal(err)
	}
}

func TestRangeIPsAndIssues(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	r, err := domain.GetRangeIPs(ctx, d.R, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Grid || r.Network != "10.0.0.0" || r.Broadcast != "10.0.0.255" || len(r.Gateways) != 1 || r.Gateways[0] != "10.0.0.1" || len(r.IPs) != 2 ||
		r.IPs[0].Serial == nil || *r.IPs[0].Serial != "SN-A" || r.IPs[0].Status != "Used" || r.IPs[1].Warning == nil || !r.FreeIPs {
		t.Errorf("%+v", r)
	}
	if _, err := domain.GetRangeIPs(ctx, d.R, 99); err != domain.ErrNotFound {
		t.Errorf("range lạ: %v", err)
	}

	if _, err := d.W.Exec(`INSERT INTO pending_issues(kind, target, detail) VALUES ('Tên tạm', 'MGMT-01', 'chưa có tên thật')`); err != nil {
		t.Fatal(err)
	}
	if err := domain.ResolveIssue(ctx, d, op, 1, true); err != nil {
		t.Fatal(err)
	}
	list, _ := domain.ListIssues(ctx, d.R)
	if len(list) != 1 || list[0].ResolvedAt == nil || *list[0].ResolvedBy != "test" {
		t.Fatalf("%+v", list)
	}
	if n, _ := domain.CountOpenIssues(ctx, d.R); n != 0 {
		t.Error("còn mục mở")
	}
	if err := domain.ResolveIssue(ctx, d, op, 1, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := domain.CountOpenIssues(ctx, d.R); n != 1 {
		t.Error("mở lại chưa được")
	}
	page, _ := domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"issue"}})
	if len(page.Items) != 2 || page.Items[0].ObjectLabel != "MGMT-01" {
		t.Errorf("lịch sử: %+v", page.Items)
	}
}
