package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Màu model server, màu port và màu model switch: lưu, chuẩn hóa, ghi lịch sử, hiện ở Rack view.
func TestModelColors(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	bad := model1(port0, port1, mgmt)
	bad.Color = strp("red")
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, bad); err == nil {
		t.Fatal("màu sai dạng phải bị chặn")
	}

	p0 := port0
	p0.Color = strp(" #FF0000 ")
	req := model1(p0, port1, mgmt)
	req.Color = strp("#0D9488")
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, req); err != nil {
		t.Fatal(err)
	}
	models, err := domain.ListServerModels(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	var m domain.ServerModelRow
	for _, x := range models {
		if x.ID == 1 {
			m = x
		}
	}
	if m.Color == nil || *m.Color != "#0d9488" {
		t.Fatalf("màu model sai: %v", m.Color)
	}
	for _, p := range m.Ports {
		want := ""
		if p.Name == "port0" {
			want = "#ff0000"
		}
		got := ""
		if p.Color != nil {
			got = *p.Color
		}
		if got != want {
			t.Fatalf("màu %s = %q, muốn %q", p.Name, got, want)
		}
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'server_model' AND new_value LIKE '%#0d9488%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("lịch sử đổi màu: %d dòng, muốn 1", n)
	}

	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{
		Name: "QFX-4", Ports: 4, UHeight: 1, Color: strp("#7C3AED"),
	}); err != nil {
		t.Fatal(err)
	}

	racks, err := domain.ListRacks(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	var server, leaf *domain.RackItem
	for i := range racks[1].Items {
		it := &racks[1].Items[i]
		if it.Type == "server" && it.ID == 1 {
			server = it
		}
		if it.Type == "switch" && it.ID == 1 {
			leaf = it
		}
	}
	if server == nil || leaf == nil {
		t.Fatal("thiếu SN-A hoặc LEAF-01 trong rack F12")
	}
	if server.Color == nil || *server.Color != "#0d9488" || leaf.Color == nil || *leaf.Color != "#7c3aed" {
		t.Fatalf("màu ở Rack view sai: server %v, switch %v", server.Color, leaf.Color)
	}
	// SN-A: port0 (đỏ) và port1 (mặc định) cùng cắm LEAF-01 member 0 → 2 dây vì khác màu.
	if len(server.Links) != 2 {
		t.Fatalf("muốn 2 dây, được %+v", server.Links)
	}
	for _, l := range server.Links {
		if l.SwitchID != 1 || l.MemberNo != 0 || l.Kind != "Data" || len(l.Ports) != 1 {
			t.Fatalf("dây sai: %+v", l)
		}
	}
	if c := server.Links[0].Cables; len(c) != 1 || c[0].SwitchLocation == "" || !strings.HasPrefix(c[0].SwitchPort, "et-0/0/") {
		t.Fatalf("dây ở rack phải có tọa độ switch: %+v", c)
	}
	if !strings.Contains(server.Links[0].Ports[0], "et-0/0/") {
		t.Fatalf("tên lỗ switch sai: %v", server.Links[0].Ports)
	}

	// Cùng màu → gộp thành 1 dây.
	p0.Color = nil
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, model1(p0, port1, mgmt)); err != nil {
		t.Fatal(err)
	}
	racks, err = domain.ListRacks(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range racks[1].Items {
		if it.Type == "server" && it.ID == 1 && (len(it.Links) != 1 || len(it.Links[0].Ports) != 2) {
			t.Fatalf("cùng màu phải gộp 1 dây, được %+v", it.Links)
		}
	}
}
