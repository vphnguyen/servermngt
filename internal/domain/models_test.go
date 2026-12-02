package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func intp(n int) *int           { return &n }
func floatp(f float64) *float64 { return &f }

// Model 1 trong dữ liệu mẫu: port0 (id 1, có dây), port1 (id 2, có dây), mgmt (id 3).
func model1(ports ...domain.ModelPort) domain.ServerModelUpdate {
	return domain.ServerModelUpdate{
		Name: "HLS-2P-4U", UHeight: 4, PSUCount: intp(2), PSUWatt: floatp(1600), LoadFactor: floatp(0.35), Ports: ports,
	}
}

var (
	port0 = domain.ModelPort{ID: 1, Name: "port0", Kind: "Data", Speed: "25G"}
	port1 = domain.ModelPort{ID: 2, Name: "port1", Kind: "Data", Speed: "25G"}
	mgmt  = domain.ModelPort{ID: 3, Name: "mgmt", Kind: "Mgmt", Speed: "1G"}
)

func TestServerModelValidation(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	var rule *domain.RuleError
	bad := []domain.ServerModelUpdate{
		func() domain.ServerModelUpdate { m := model1(port0); m.Name = " "; return m }(),
		func() domain.ServerModelUpdate { m := model1(port0); m.UHeight = 0; return m }(),
		func() domain.ServerModelUpdate { m := model1(port0); m.LoadFactor = floatp(1.5); return m }(),
		model1(port0, mgmt, domain.ModelPort{Name: "mgmt2", Kind: "Mgmt", Speed: "1G"}),            // 2 port Mgmt
		model1(port0, domain.ModelPort{Name: "port0", Kind: "Data", Speed: "25G"}),                 // trùng tên
		model1(domain.ModelPort{Name: "x", Kind: "Data", Speed: "25Gbps"}),                         // tốc độ sai
		model1(domain.ModelPort{ID: 4, Name: "port0", Kind: "Data", Speed: "10G"}),                 // port của model khác
		func() domain.ServerModelUpdate { m := model1(port0); m.Name = "NO-POWER-1U"; return m }(), // trùng tên model
	}
	for i, req := range bad {
		if _, err := domain.PreviewServerModel(ctx, d, 1, req); !errors.As(err, &rule) {
			t.Errorf("case %d phải lỗi nhập liệu, được %v", i, err)
		}
	}
	if _, err := domain.PreviewServerModel(ctx, d, 99, model1()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("model không tồn tại: %v", err)
	}
	imp, err := domain.PreviewServerModel(ctx, d, 1, model1(port0, port1, mgmt))
	if err != nil || imp.Changed {
		t.Fatalf("giữ nguyên thì không có thay đổi: %+v %v", imp, err)
	}
}

func TestUpdateServerModelRemovesCablesAndShowsImpact(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	if _, err := d.W.Exec(`UPDATE racks SET power_limit_w = 1500 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}

	// Bỏ port1 (đang có dây), thêm port2, tăng công suất lên 2×2000×0.5 = 2000 W.
	req := model1(port0, domain.ModelPort{Name: "port2", Kind: "Data", Speed: "25g"}, mgmt)
	req.PSUWatt, req.LoadFactor = floatp(2000), floatp(0.5)

	imp, err := domain.PreviewServerModel(ctx, d, 1, req)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Servers != 2 || imp.ActiveServers != 1 || imp.CablesRemoved != 1 ||
		strings.Join(imp.RemovedPorts, ",") != "port1" || strings.Join(imp.AddedPorts, ",") != "port2" {
		t.Fatalf("tác động sai: %+v", imp)
	}
	if *imp.PowerBeforeW != 1120 || *imp.PowerAfterW != 2000 {
		t.Fatalf("công suất trước/sau sai: %v → %v", *imp.PowerBeforeW, *imp.PowerAfterW)
	}
	if len(imp.RacksOver) != 1 || imp.RacksOver[0].Rack != "L03_01.F12" || imp.RacksOver[0].AfterW != 2000 || imp.RacksOver[0].WasOver {
		t.Fatalf("rack vượt ngưỡng sai: %+v", imp.RacksOver)
	}
	// Preview không ghi gì.
	var n int
	d.R.QueryRow(`SELECT count(*) FROM connections WHERE server_id = 1`).Scan(&n)
	if n != 2 {
		t.Fatalf("preview không được gỡ dây, còn %d dây", n)
	}

	if _, err := domain.UpdateServerModel(ctx, d, who, 1, req); err != nil {
		t.Fatal(err)
	}
	d.R.QueryRow(`SELECT count(*) FROM connections WHERE server_id = 1`).Scan(&n)
	if n != 1 {
		t.Fatalf("phải còn 1 dây, được %d", n)
	}
	var speed string
	if err := d.R.QueryRow(`SELECT speed FROM server_model_ports WHERE model_id = 1 AND name = 'port2'`).Scan(&speed); err != nil || speed != "25G" {
		t.Fatalf("port mới phải được thêm (tốc độ chuẩn hóa): %q %v", speed, err)
	}
	// Server vẫn cắm cụm L03 qua port0 → IP hợp lệ, không bị gắn cờ mới.
	d.R.QueryRow(`SELECT count(*) FROM ips WHERE server_id = 1 AND warning IS NOT NULL AND warning <> 'Rút dây'`).Scan(&n)
	if n != 0 {
		t.Fatalf("không được gắn cờ IP khi server còn cắm đúng cụm, có %d", n)
	}
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'server' AND object_id = 1 AND action = 'Gỡ dây do sửa model'`).Scan(&n)
	if n != 1 {
		t.Fatalf("thiếu lịch sử gỡ dây trên server: %d", n)
	}
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'server_model' AND object_id = 1`).Scan(&n)
	if n != 1 {
		t.Fatalf("thiếu lịch sử sửa model: %d", n)
	}

	// Bỏ nốt port0 → server không còn cắm vào cụm L03 → IP gắn cờ (quy tắc 4), IP vẫn giữ.
	var p2 int64
	d.R.QueryRow(`SELECT id FROM server_model_ports WHERE model_id = 1 AND name = 'port2'`).Scan(&p2)
	req2 := req
	req2.Ports = []domain.ModelPort{{ID: p2, Name: "port2", Kind: "Data", Speed: "25G"}, mgmt}
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, req2); err != nil {
		t.Fatal(err)
	}
	var total, warned int
	d.R.QueryRow(`SELECT count(*), sum(warning IS NOT NULL) FROM ips WHERE server_id = 1`).Scan(&total, &warned)
	if total != 2 || warned != 2 {
		t.Fatalf("IP phải giữ lại và gắn cờ: %d IP, %d cờ", total, warned)
	}
}

func TestUpdateServerModelBlocksUnitOverlap(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	// SN-A ở U4 trong F12; MGMT-01 ở U38, LEAF-01 ở U40. Cao 40U → U4–U43: chồng và vượt 42U.
	req := model1(port0, port1, mgmt)
	req.UHeight = 40
	imp, err := domain.PreviewServerModel(ctx, d, 1, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(imp.Blocks) != 3 {
		t.Fatalf("phải có 3 lý do chặn (vượt rack, chồng 2 switch), được %v", imp.Blocks)
	}
	var rule *domain.RuleError
	if _, err := domain.UpdateServerModel(ctx, d, audit.Actor{Name: "qt"}, 1, req); !errors.As(err, &rule) {
		t.Fatalf("phải chặn, được %v", err)
	}
	var u int
	d.R.QueryRow(`SELECT u_height FROM server_models WHERE id = 1`).Scan(&u)
	if u != 4 {
		t.Fatalf("model không được đổi khi bị chặn, u=%d", u)
	}
	// Cao 6U → U4–U9: vẫn trống, được phép.
	req.UHeight = 6
	if _, err := domain.UpdateServerModel(ctx, d, audit.Actor{Name: "qt"}, 1, req); err != nil {
		t.Fatal(err)
	}
}

func TestUnitConflictsIgnoresExistingOverlap(t *testing.T) {
	items := []domain.UnitItem{
		{Kind: "server", ID: 1, Label: "A", ModelID: 7, RackID: 1, Rack: "R", UCount: 42, UStart: 1, UHeight: 2},
		{Kind: "server", ID: 2, Label: "B", ModelID: 8, RackID: 1, Rack: "R", UCount: 42, UStart: 2, UHeight: 1}, // đã chồng A từ trước
		{Kind: "server", ID: 3, Label: "C", ModelID: 8, RackID: 1, Rack: "R", UCount: 42, UStart: 5, UHeight: 1},
	}
	target := func(it domain.UnitItem) bool { return it.ModelID == 7 }
	if got := domain.UnitConflicts(items, target, 3); len(got) != 0 {
		t.Fatalf("chồng có sẵn không tính, U1–U3 không chạm C: %v", got)
	}
	if got := domain.UnitConflicts(items, target, 5); len(got) != 1 || !strings.Contains(got[0], "chồng lên C U5") {
		t.Fatalf("U1–U5 chồng C: %v", got)
	}
}

func TestUpdateSwitchModel(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError

	// QFX-4: LEAF-01 port 0, 1 có dây; MGMT-01 trống. Giảm còn 1 port → port 1 của LEAF-01 bận → chặn.
	imp, err := domain.PreviewSwitchModel(ctx, d, 1, domain.SwitchModelUpdate{Name: "QFX-4", Ports: 1, UHeight: 1})
	if err != nil || imp.Switches != 2 || len(imp.Blocks) != 1 || !strings.Contains(imp.Blocks[0], "LEAF-01 0/0/1") {
		t.Fatalf("preview giảm port sai: %+v %v", imp, err)
	}
	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{Name: "QFX-4", Ports: 1, UHeight: 1}); !errors.As(err, &rule) {
		t.Fatalf("phải chặn bỏ port đang có dây, được %v", err)
	}

	count := func() int {
		var n int
		d.R.QueryRow(`SELECT count(*) FROM switch_ports`).Scan(&n)
		return n
	}
	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{Name: "QFX-6", Ports: 6, UHeight: 1}); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 12 {
		t.Fatalf("2 switch × 6 port = 12, được %d", n)
	}
	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{Name: "QFX-6", Ports: 2, UHeight: 1}); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 4 {
		t.Fatalf("2 switch × 2 port = 4, được %d", n)
	}
	// MGMT-01 ở U38, LEAF-01 ở U40: cao 3U → MGMT-01 U38–U40 chồng LEAF-01 → chặn.
	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{Name: "QFX-6", Ports: 2, UHeight: 3}); !errors.As(err, &rule) {
		t.Fatalf("phải chặn chồng U, được %v", err)
	}
	var n int
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'switch_model'`).Scan(&n)
	if n != 2 {
		t.Fatalf("phải có 2 dòng lịch sử model switch, được %d", n)
	}
	rows, _ := domain.ListSwitchModels(ctx, d.R)
	if rows[0].Name != "QFX-6" || rows[0].Ports != 2 || rows[0].SwitchCount != 2 || rows[0].PortsUsed != 2 {
		t.Fatalf("ListSwitchModels sai: %+v", rows[0])
	}
}
