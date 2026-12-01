package domain_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

var actor = audit.Actor{Name: "test"}

func seeded(t *testing.T) *db.DB {
	t.Helper()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	return d
}

// wantRule kiểm tra err là RuleError và thông báo có chứa sub.
func wantRule(t *testing.T, err error, sub string) {
	t.Helper()
	var re *domain.RuleError
	if !errors.As(err, &re) {
		t.Fatalf("muốn RuleError chứa %q, được %v", sub, err)
	}
	if !strings.Contains(re.Msg, sub) {
		t.Fatalf("thông báo %q không chứa %q", re.Msg, sub)
	}
}

func historyActions(t *testing.T, d *db.DB, serverID int64) []string {
	t.Helper()
	rows, err := d.R.Query(`SELECT action FROM history WHERE object_type = 'server' AND object_id = ? ORDER BY id`, serverID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		rows.Scan(&a)
		out = append(out, a)
	}
	return out
}

func ipsOf(t *testing.T, d *db.DB, serverID int64) map[string]string {
	t.Helper()
	srv, err := domain.GetServer(context.Background(), d.R, serverID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, ip := range srv.IPs {
		w := ""
		if ip.Warning != nil {
			w = *ip.Warning
		}
		out[ip.Address] = w
	}
	return out
}

// Quy tắc 1: chỉ gán IP khi server cắm vào switch thuộc cụm của range.
func TestAssignRequiresClusterConnection(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	_, err := domain.AssignIPs(ctx, d, actor, 2, domain.AssignRequest{RangeID: 1})
	wantRule(t, err, "chưa cắm vào switch nào thuộc cụm L03")

	if err := domain.Connect(ctx, d, actor, 2, domain.ConnectRequest{TemplatePortID: 4, SwitchPortID: 3}); err != nil {
		t.Fatal(err)
	}
	got, err := domain.AssignIPs(ctx, d, actor, 2, domain.AssignRequest{RangeID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"10.0.0.2"}) {
		t.Fatalf("muốn IP trống đầu tiên 10.0.0.2, được %v", got)
	}

	// Cụm MGMT chưa cắm → không lấy được IP mgmt.
	_, err = domain.AssignIPs(ctx, d, actor, 2, domain.AssignRequest{RangeID: 2})
	wantRule(t, err, "cụm MGMT")
}

// Quy tắc 2: Unlinked/Anycast/Parent và range "Không còn dùng" không cấp IP; giữ chỗ network/gateway/broadcast.
func TestAssignRangeRestrictions(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	_, err := domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 3})
	wantRule(t, err, "chưa gắn switch")
	_, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 4})
	wantRule(t, err, "Không còn dùng")

	for addr, sub := range map[string]string{
		"10.0.0.0":   "giữ chỗ",
		"10.0.0.1":   "giữ chỗ",
		"10.0.0.255": "giữ chỗ",
		"10.0.0.10":  "đã được cấp cho server SN-A",
		"10.0.1.5":   "không thuộc range",
		"abc":        "không hợp lệ",
	} {
		_, err := domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 1, Address: addr})
		wantRule(t, err, sub)
	}
	_, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 1, Address: "10.0.0.50", Count: 2})
	wantRule(t, err, "Chỉ nhập địa chỉ cụ thể khi cấp 1 IP")
}

// Quy tắc 3: cấp N IP một lần, lấy IP trống đầu tiên; báo lỗi khi không đủ.
func TestAssignManyAndExhaust(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	got, err := domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 1, Count: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"10.0.0.2", "10.0.0.3", "10.0.0.4"}) {
		t.Fatalf("cấp 3 IP: %v", got)
	}
	got, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 1, Address: " 10.0.0.200 "})
	if err != nil || !slices.Equal(got, []string{"10.0.0.200"}) {
		t.Fatalf("cấp IP cụ thể: %v %v", got, err)
	}

	// Range mgmt /29 có 5 IP cấp được.
	if err := domain.Connect(ctx, d, actor, 1, domain.ConnectRequest{TemplatePortID: 3, SwitchPortID: 5}); err != nil {
		t.Fatal(err)
	}
	_, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 2, Count: 6})
	wantRule(t, err, "chỉ còn 5 IP trống")
	if _, err := domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 2, Count: 5}); err != nil {
		t.Fatal(err)
	}
	_, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 2, Count: 1})
	wantRule(t, err, "chỉ còn 0 IP trống")
	_, err = domain.AssignIPs(ctx, d, actor, 1, domain.AssignRequest{RangeID: 1, Count: domain.MaxAssign + 1})
	wantRule(t, err, "từ 1 đến")

	if n := strings.Count(strings.Join(historyActions(t, d, 1), ","), "Gán IP"); n != 3 {
		t.Fatalf("muốn 3 dòng lịch sử Gán IP, được %d", n)
	}
}

// Quy tắc 4: rút dây → IP giữ lại + cờ cảnh báo; cắm lại đúng cụm → gỡ cờ.
func TestDisconnectFlagsIPs(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	// Cắm port0 của server 1 đang có dây; rút port1 vẫn còn port0 cùng cụm → không cảnh báo.
	if err := domain.Disconnect(ctx, d, actor, 1, 2); err != nil {
		t.Fatal(err)
	}
	ips := ipsOf(t, d, 1)
	if ips["10.0.0.10"] != "" || ips["10.0.0.11"] != "" {
		t.Fatalf("còn cắm cụm L03 thì không cảnh báo (cờ cũ được gỡ): %v", ips)
	}

	if err := domain.Disconnect(ctx, d, actor, 1, 1); err != nil {
		t.Fatal(err)
	}
	ips = ipsOf(t, d, 1)
	if len(ips) != 2 {
		t.Fatalf("rút dây phải giữ lại IP, còn %v", ips)
	}
	for a, w := range ips {
		if !strings.Contains(w, "cụm L03") {
			t.Fatalf("IP %s phải có cờ cảnh báo, được %q", a, w)
		}
	}

	if err := domain.Connect(ctx, d, actor, 1, domain.ConnectRequest{TemplatePortID: 1, SwitchPortID: 3}); err != nil {
		t.Fatal(err)
	}
	for a, w := range ipsOf(t, d, 1) {
		if w != "" {
			t.Fatalf("cắm lại cụm L03 phải gỡ cờ của %s, còn %q", a, w)
		}
	}

	want := []string{"Rút dây", "Rút dây", "Cắm dây"}
	if got := historyActions(t, d, 1); !slices.Equal(got, want) {
		t.Fatalf("lịch sử = %v, muốn %v", got, want)
	}
	err := domain.Disconnect(ctx, d, actor, 1, 2)
	wantRule(t, err, "chưa cắm dây")
}

// Quy tắc 10: không cắm 2 dây vào 1 port; cùng các chặn khác khi cắm dây.
func TestConnectRules(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	err := domain.Connect(ctx, d, actor, 2, domain.ConnectRequest{TemplatePortID: 4, SwitchPortID: 1})
	wantRule(t, err, "đã có dây của server srv-a (SN-A)")
	err = domain.Connect(ctx, d, actor, 2, domain.ConnectRequest{TemplatePortID: 4, SwitchPortID: 4})
	wantRule(t, err, "Không dùng")
	err = domain.Connect(ctx, d, actor, 1, domain.ConnectRequest{TemplatePortID: 1, SwitchPortID: 3})
	wantRule(t, err, "đã cắm vào LEAF-01")
	err = domain.Connect(ctx, d, actor, 2, domain.ConnectRequest{TemplatePortID: 1, SwitchPortID: 3})
	wantRule(t, err, "không thuộc template")
	err = domain.Connect(ctx, d, actor, 3, domain.ConnectRequest{TemplatePortID: 1, SwitchPortID: 3})
	wantRule(t, err, "thu hồi")
	err = domain.Connect(ctx, d, actor, 2, domain.ConnectRequest{TemplatePortID: 4, SwitchPortID: 999})
	wantRule(t, err, "không tồn tại")
	if err := domain.Connect(ctx, d, actor, 999, domain.ConnectRequest{TemplatePortID: 4, SwitchPortID: 3}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("server không tồn tại: %v", err)
	}
	if got := historyActions(t, d, 2); len(got) != 0 {
		t.Fatalf("thao tác bị chặn không được ghi lịch sử: %v", got)
	}
}

func TestReleaseIP(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()
	srv, _ := domain.GetServer(ctx, d.R, 1)
	id := srv.IPs[0].ID

	if err := domain.ReleaseIP(ctx, d, actor, 2, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("gỡ IP của server khác phải là NotFound: %v", err)
	}
	if err := domain.ReleaseIP(ctx, d, actor, 1, id); err != nil {
		t.Fatal(err)
	}
	if _, ok := ipsOf(t, d, 1)[srv.IPs[0].Address]; ok {
		t.Fatal("IP vẫn còn sau khi gỡ")
	}
	srv, _ = domain.GetServer(ctx, d.R, 1)
	if len(srv.History) != 1 || srv.History[0].Action != "Gỡ IP" || !strings.Contains(*srv.History[0].Old, "10.0.0.10") {
		t.Fatalf("lịch sử gỡ IP sai: %+v", srv.History)
	}
}

func TestIPOptions(t *testing.T) {
	d := seeded(t)
	ctx := context.Background()

	opts, err := domain.IPOptionsFor(ctx, d.R, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opts.Clusters, []string{"L03"}) || len(opts.Ranges) != 1 {
		t.Fatalf("server 1 chỉ cắm cụm L03, chỉ được range 1: %+v", opts)
	}
	r := opts.Ranges[0]
	if r.ID != 1 || r.Suggestion != "10.0.0.2" || r.FreeCount != 253-2 {
		t.Fatalf("range 1 sai: %+v", r)
	}

	opts, _ = domain.IPOptionsFor(ctx, d.R, 2)
	if len(opts.Clusters) != 0 || len(opts.Ranges) != 0 {
		t.Fatalf("server chưa cắm dây không có range nào: %+v", opts)
	}
	if _, err := domain.IPOptionsFor(ctx, d.R, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("server không tồn tại: %v", err)
	}
}

func TestListSwitchPorts(t *testing.T) {
	d := seeded(t)
	ports, err := domain.ListSwitchPorts(context.Background(), d.R, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 4 {
		t.Fatalf("muốn 4 port, được %d", len(ports))
	}
	if ports[0].Name != "et-0/0/0" || ports[0].Server != "srv-a (SN-A)" || ports[0].ServerPort != "port0" {
		t.Errorf("port đã cắm sai: %+v", ports[0])
	}
	if ports[2].Name != "0/0/2" || ports[2].ServerID != nil || !ports[3].Unusable {
		t.Errorf("port trống/không dùng sai: %+v %+v", ports[2], ports[3])
	}
	if _, err := domain.ListSwitchPorts(context.Background(), d.R, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("switch không tồn tại: %v", err)
	}
}
