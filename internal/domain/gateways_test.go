package domain_test

import (
	"context"
	"net/netip"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Quy tắc 2 với nhiều gateway: mọi gateway đều giữ chỗ; Anycast không giữ chỗ network / gateway / broadcast.
func TestMultiGatewayReserved(t *testing.T) {
	r, err := domain.ParseRange("10.0.0.0/29", "10.0.0.3; 10.0.0.1,10.0.0.2 10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if got := domain.FormatGateways(r.Gateways); got != "10.0.0.1, 10.0.0.2, 10.0.0.3" {
		t.Errorf("gateways = %q", got)
	}
	if r.UsableCount() != 3 {
		t.Errorf("usable = %d, muốn 3 (8 - network - broadcast - 3 gateway)", r.UsableCount())
	}
	free := r.FreeAddrs(nil, 10)
	if len(free) != 3 || free[0] != netip.MustParseAddr("10.0.0.4") {
		t.Errorf("free = %v", free)
	}
	if _, err := domain.ParseRange("10.0.0.0/29", "10.0.0.1, x"); err == nil {
		t.Error("gateway sai phải lỗi")
	}

	r.Anycast = true
	if r.UsableCount() != 8 || r.Reserved(netip.MustParseAddr("10.0.0.0")) || r.Reserved(netip.MustParseAddr("10.0.0.1")) ||
		r.Reserved(netip.MustParseAddr("10.0.0.7")) {
		t.Errorf("Anycast không giữ chỗ: usable %d", r.UsableCount())
	}
}

func TestAddRemoveGateway(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	gw, err := domain.AddGateway(ctx, d, op, 1, "10.0.0.3")
	if err != nil || gw != "10.0.0.1, 10.0.0.3" {
		t.Fatalf("%q %v", gw, err)
	}
	if gw, err = domain.AddGateway(ctx, d, op, 1, "10.0.0.2"); err != nil || gw != "10.0.0.1, 10.0.0.2, 10.0.0.3" {
		t.Fatalf("%q %v", gw, err)
	}
	r, err := domain.GetRangeIPs(ctx, d.R, 1)
	if err != nil || len(r.Gateways) != 3 {
		t.Fatalf("%v %v", err, r.Gateways)
	}
	// Gateway giữ chỗ: không thêm IP không gắn server vào đó.
	if _, err := domain.CreateIP(ctx, d, op, 1, domain.IPSave{Address: "10.0.0.2"}); err == nil {
		t.Error("IP trùng gateway phải bị chặn")
	}

	if _, err := d.W.ExecContext(ctx, `INSERT INTO ip_ranges(id, cidr, kind, link, gateway) VALUES (5, '10.7.0.0/29', 'Data', 'Anycast', '10.7.0.1')`); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		rng  int64
		addr string
	}{
		"trùng gateway":   {1, "10.0.0.1"},
		"network":         {1, "10.0.0.0"},
		"broadcast":       {1, "10.0.0.255"},
		"ngoài subnet":    {1, "10.0.1.1"},
		"IP đang cấp":     {1, "10.0.0.10"},
		"không hợp lệ":    {1, "10.0.0"},
		"Anycast":         {5, "10.7.0.2"},
		"subnet không có": {99, "10.0.0.5"},
	} {
		if _, err := domain.AddGateway(ctx, d, op, c.rng, c.addr); err == nil {
			t.Errorf("%s: phải bị chặn", name)
		}
	}

	// Anycast: gateway lưu trong DB bị bỏ qua — địa chỉ đó (và network / broadcast) thêm IP được.
	for _, a := range []string{"10.7.0.0", "10.7.0.1", "10.7.0.7"} {
		if _, err := domain.CreateIP(ctx, d, op, 5, domain.IPSave{Address: a}); err != nil {
			t.Errorf("Anycast %s: %v", a, err)
		}
	}
	if r, err := domain.GetRangeIPs(ctx, d.R, 5); err != nil || !r.Anycast || len(r.Gateways) != 0 {
		t.Errorf("%v %+v", err, r)
	}

	if gw, err = domain.RemoveGateway(ctx, d, op, 1, "10.0.0.1"); err != nil || gw != "10.0.0.2, 10.0.0.3" {
		t.Fatalf("%q %v", gw, err)
	}
	if _, err := domain.RemoveGateway(ctx, d, op, 1, "10.0.0.1"); err == nil {
		t.Error("bỏ gateway không có phải lỗi")
	}
	if _, err := domain.CreateIP(ctx, d, op, 1, domain.IPSave{Address: "10.0.0.1"}); err != nil {
		t.Errorf("bỏ gateway xong địa chỉ thành trống: %v", err)
	}
	var n int
	if err := d.R.QueryRowContext(ctx, `SELECT count(*) FROM history WHERE action IN ('Thêm gateway', 'Bỏ gateway')`).Scan(&n); err != nil || n != 3 {
		t.Errorf("history = %d %v", n, err)
	}
}

func TestGatewayDefault(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	who := audit.Actor{Name: "qt"}
	if n, err := domain.GetGatewayDefault(ctx, d.R); err != nil || n != domain.DefaultGatewayCount {
		t.Fatalf("mặc định %d %v", n, err)
	}
	if _, err := domain.SetGatewayDefault(ctx, d, who, 0); err != nil {
		t.Fatal(err)
	}
	if n, _ := domain.GetGatewayDefault(ctx, d.R); n != 0 {
		t.Errorf("sau khi đặt 0: %d", n)
	}
	for _, bad := range []int{-1, domain.MaxGatewayCount + 1} {
		if _, err := domain.SetGatewayDefault(ctx, d, who, bad); err == nil {
			t.Errorf("%d phải lỗi", bad)
		}
	}
}

// Import: cột Gateway nhận nhiều địa chỉ cách nhau dấu phẩy; chặn network / broadcast, trừ Anycast.
func TestImportMultiGateway(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	who := audit.Actor{Name: "qt"}
	res, err := domain.ApplyImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{
		{Row: 2, CIDR: "10.0.0.0/24", Gateway: "10.0.0.1, 10.0.0.2"},
	}})
	if err != nil {
		t.Fatalf("%v %+v", err, res)
	}
	r, err := domain.GetRangeIPs(ctx, d.R, 1)
	if err != nil || len(r.Gateways) != 2 || r.Gateways[1] != "10.0.0.2" {
		t.Fatalf("%v %v", err, r.Gateways)
	}
	for gw, sub := range map[string]string{"10.0.0.0": "network/broadcast", "10.0.0.2, 10.0.0.255": "network/broadcast", "10.0.0.2, 10.0.0.10": "đang được cấp"} {
		res, err := domain.PreviewImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{{Row: 2, CIDR: "10.0.0.0/24", Gateway: gw}}})
		if err != nil || !hasErr(rowFor(t, res, "Range", 2), sub) {
			t.Errorf("gateway %s phải lỗi %q: %v", gw, sub, err)
		}
	}
}

// Anycast / Master Subnet: chặn gateway mới hoặc đổi gateway; gateway cũ đang lưu giữ nguyên.
func TestImportGatewayAnycastParent(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	who := audit.Actor{Name: "qt"}
	for _, link := range []string{domain.LinkTextAnycast, domain.LinkTextParent} {
		res, err := domain.PreviewImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{
			{Row: 2, CIDR: "10.99.0.0/29", Kind: "Data", Link: link, Gateway: "10.99.0.1"},
		}})
		if err != nil || !hasErr(rowFor(t, res, "Range", 2), "không có gateway") {
			t.Errorf("%s mới kèm gateway phải lỗi: %v", link, err)
		}
		res, err = domain.PreviewImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{
			{Row: 2, CIDR: "10.99.0.0/29", Kind: "Data", Link: link},
		}})
		if err != nil || len(rowFor(t, res, "Range", 2).Errors) > 0 {
			t.Errorf("%s mới không gateway phải được: %v %+v", link, err, res)
		}
	}
	// Subnet cụm có gateway → đổi sang Anycast giữ nguyên gateway: được; đổi gateway khác: chặn.
	if _, err := d.W.ExecContext(ctx, `UPDATE ip_ranges SET gateway = '10.0.0.1,10.0.0.2' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var cidr string
	if err := d.R.QueryRowContext(ctx, `SELECT cidr FROM ip_ranges WHERE id = 1`).Scan(&cidr); err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.ExecContext(ctx, `UPDATE ip_ranges SET link = 'Anycast', cluster_id = NULL, vlan_id = NULL, zone_id = NULL WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	res, err := domain.PreviewImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{{Row: 2, CIDR: cidr, Gateway: "10.0.0.1, 10.0.0.2", Note: "x"}}})
	if err != nil || len(rowFor(t, res, "Range", 2).Errors) > 0 {
		t.Errorf("Anycast giữ gateway cũ phải được: %v %+v", err, rowFor(t, res, "Range", 2))
	}
	res, err = domain.PreviewImport(ctx, d, who, domain.ImportData{Ranges: []domain.ImportRange{{Row: 2, CIDR: cidr, Gateway: "10.0.0.3"}}})
	if err != nil || !hasErr(rowFor(t, res, "Range", 2), "không có gateway") {
		t.Errorf("Anycast đổi gateway phải lỗi: %v", err)
	}
}
