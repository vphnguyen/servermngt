package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestNormalizeMAC(t *testing.T) {
	for in, want := range map[string]string{
		"AA:BB:CC:DD:EE:FF": "aa:bb:cc:dd:ee:ff",
		"aa-bb-cc-dd-ee-ff": "aa:bb:cc:dd:ee:ff",
		"aabb.ccdd.eeff":    "aa:bb:cc:dd:ee:ff",
		"aabbccddeeff":      "aa:bb:cc:dd:ee:ff",
		"":                  "",
	} {
		if got, ok := domain.NormalizeMAC(in); !ok || got != want {
			t.Errorf("%q → %q %v", in, got, ok)
		}
	}
	if _, ok := domain.NormalizeMAC("aa:bb:cc"); ok {
		t.Error("MAC thiếu phải lỗi")
	}
}

// IP không gắn server: miễn quy tắc 1, vẫn giữ quy tắc 2 (giữ chỗ, subnet chưa gắn / không còn dùng),
// địa chỉ và hostname không trùng; Anycast chỉ nhận IP không gắn server.
func TestFreeIPs(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	// Range 2 (cụm 2): server 1 không cắm cụm 2 nhưng IP không gắn server vẫn thêm được.
	id, err := domain.CreateIP(ctx, d, op, 2, domain.IPSave{Address: "10.9.0.3", MAC: "AABB.CCDD.EEFF", Hostname: "Printer-1"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := domain.GetRangeIPs(ctx, d.R, 2)
	if err != nil || len(r.IPs) != 1 || r.IPs[0].ServerID != nil || r.IPs[0].Status != "Reserved" ||
		r.IPs[0].MAC == nil || *r.IPs[0].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("%v %+v", err, r.IPs)
	}

	for name, c := range map[string]struct {
		rng int64
		ip  domain.IPSave
	}{
		"gateway":              {2, domain.IPSave{Address: "10.9.0.1"}},
		"broadcast":            {2, domain.IPSave{Address: "10.9.0.7"}},
		"ngoài subnet":         {2, domain.IPSave{Address: "10.9.1.3"}},
		"trùng địa chỉ":        {1, domain.IPSave{Address: "10.0.0.10"}},
		"trùng hostname":       {2, domain.IPSave{Address: "10.9.0.4", Hostname: "printer-1"}},
		"subnet chưa gắn":      {3, domain.IPSave{Address: "10.1.0.3"}},
		"không còn dùng":       {4, domain.IPSave{Address: "10.2.0.3"}},
		"trạng thái sai":       {2, domain.IPSave{Address: "10.9.0.4", Status: "Busy"}},
		"hostname sai":         {2, domain.IPSave{Address: "10.9.0.4", Hostname: "a b"}},
		"MAC sai":              {2, domain.IPSave{Address: "10.9.0.4", MAC: "xyz"}},
		"địa chỉ không hợp lệ": {2, domain.IPSave{Address: "10.9.0"}},
	} {
		if _, err := domain.CreateIP(ctx, d, op, c.rng, c.ip); !isRule(err) {
			t.Errorf("%s phải bị chặn: %v", name, err)
		}
	}

	// IP đã giữ chỗ không cấp cho server được.
	if _, err := domain.AssignIPs(ctx, d, op, 1, domain.AssignRequest{RangeID: 1, Address: "10.0.0.10"}); !isRule(err) {
		t.Errorf("trùng IP server: %v", err)
	}

	// Sửa: đổi trạng thái, bỏ MAC; hostname trùng IP khác bị chặn.
	if err := domain.UpdateIP(ctx, d, op, id, domain.IPSave{Status: "DHCP", Owner: "NOC", Hostname: "printer-1"}); err != nil {
		t.Fatal(err)
	}
	var status, owner string
	var mac *string
	if err := d.R.QueryRow(`SELECT status, owner, mac FROM ips WHERE id = ?`, id).Scan(&status, &owner, &mac); err != nil ||
		status != "DHCP" || owner != "NOC" || mac != nil {
		t.Fatalf("%v %s %s %v", err, status, owner, mac)
	}
	var serverIP int64
	if err := d.R.QueryRow(`SELECT id FROM ips WHERE address = '10.0.0.10'`).Scan(&serverIP); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateIP(ctx, d, op, serverIP, domain.IPSave{Hostname: "PRINTER-1"}); !isRule(err) {
		t.Errorf("hostname trùng: %v", err)
	}
	if err := domain.UpdateIP(ctx, d, op, serverIP, domain.IPSave{Hostname: "web-01"}); err != nil {
		t.Fatal(err)
	}
	if err := d.R.QueryRow(`SELECT status FROM ips WHERE id = ?`, serverIP).Scan(&status); err != nil || status != "Used" {
		t.Errorf("IP server mặc định Used: %v %s", err, status)
	}

	// Xóa: IP của server phải gỡ ở trang server.
	if err := domain.DeleteIP(ctx, d, op, serverIP); !isRule(err) {
		t.Errorf("xóa IP server: %v", err)
	}
	if err := domain.DeleteIP(ctx, d, op, id); err != nil {
		t.Fatal(err)
	}
	var hist int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'range' AND object_id = 2 AND action IN ('Thêm IP', 'Sửa IP', 'Xóa IP')`).Scan(&hist); err != nil || hist != 3 {
		t.Errorf("lịch sử: %v %d", err, hist)
	}

	// Anycast: thêm IP không gắn server được, cấp cho server thì không.
	if _, err := d.W.Exec(`UPDATE ip_ranges SET link = 'Anycast', cluster_id = NULL, vlan_id = NULL, zone_id = NULL WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateIP(ctx, d, op, 3, domain.IPSave{Address: "10.1.0.3", Status: "Used"}); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.AssignIPs(ctx, d, op, 1, domain.AssignRequest{RangeID: 3}); !isRule(err) {
		t.Errorf("Anycast không cấp cho server: %v", err)
	}
	// Danh sách server, rack vẫn đọc được khi có IP không gắn server.
	if _, err := domain.ListServers(ctx, d.R); err != nil {
		t.Fatal(err)
	}
}

// Ghi đè ngưỡng công suất rack: kiểm tra khoảng, 0 = mặc định, ghi lịch sử, rack tính lại "vượt ngưỡng".
func TestRackPowerLimit(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	for _, bad := range []float64{50, 200000} {
		if err := domain.SetRackPowerLimit(ctx, d, op, 1, bad); !isRule(err) {
			t.Errorf("%v phải bị chặn: %v", bad, err)
		}
	}
	if err := domain.SetRackPowerLimit(ctx, d, op, 999, 3000); err != domain.ErrNotFound {
		t.Errorf("rack không có: %v", err)
	}
	if err := domain.SetRackPowerLimit(ctx, d, op, 1, 100); err != nil {
		t.Fatal(err)
	}
	var limit float64
	var hist int
	if err := d.R.QueryRow(`SELECT power_limit_w FROM racks WHERE id = 1`).Scan(&limit); err != nil || limit != 100 {
		t.Fatalf("%v %v", err, limit)
	}
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'rack' AND object_id = 1`).Scan(&hist); err != nil || hist != 1 {
		t.Errorf("lịch sử: %v %d", err, hist)
	}
	if err := domain.SetRackPowerLimit(ctx, d, op, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.R.QueryRow(`SELECT power_limit_w FROM racks WHERE id = 1`).Scan(&limit); err != nil || limit != domain.DefaultRackLimitW {
		t.Errorf("0 phải về mặc định: %v", limit)
	}
	h, err := domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"rack"}})
	if err != nil || len(h.Items) == 0 || h.Items[0].ObjectLabel == "" {
		t.Errorf("nhãn rack trong lịch sử: %v %+v", err, h)
	}
}

func TestListLocations(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	locs, err := domain.ListLocations(ctx, d.R)
	if err != nil || len(locs) == 0 || locs[0].Code == "" || locs[0].Site == "" {
		t.Fatalf("%v %+v", err, locs)
	}
	sw, err := domain.ListSwitches(ctx, d.R)
	if err != nil || len(sw) == 0 || sw[0].Room == "" {
		t.Fatalf("switch phải có DC/Hall: %v %+v", err, sw)
	}
}

// Không có zone "Public": Public là thuộc tính của VLAN.
func TestNoPublicZone(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	for _, name := range []string{"Public", " public ", "PUBLIC"} {
		if _, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: name}); !isRule(err) {
			t.Errorf("zone %q phải bị chặn: %v", name, err)
		}
	}
	if err := domain.UpdateZone(ctx, d, op, 1, domain.ZoneSave{Name: "Public"}); !isRule(err) {
		t.Errorf("đổi tên zone thành Public phải bị chặn: %v", err)
	}
	if _, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: "Public-Web"}); err != nil {
		t.Errorf("tên chỉ bắt đầu bằng Public vẫn được: %v", err)
	}
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.6.0.0/24", Kind: "Data", Link: "L03", Zone: "Public", VLAN: "900"}}); !isRule(err) {
		t.Errorf("nhập zone Public phải bị chặn: %v", err)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM zones WHERE lower(name) = 'public'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("không được tạo zone Public: %v %d", err, n)
	}
}

// Nhãn VLAN: Public / DMZ tự suy ra; zone không DMZ thì dùng nhãn tự đặt; không đặt tay nhãn tự suy ra.
func TestVLANTag(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	zid, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: "Web"}) // không DMZ
	if err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 300, ZoneID: &zid, Label: "dmz"}); !isRule(err) {
		t.Errorf("nhãn DMZ đặt tay phải bị chặn: %v", err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 300, ZoneID: &zid, Label: " Web  front "}); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 301, Public: true, Label: "x"}); err != nil {
		t.Fatal(err)
	}
	vs, err := domain.ListVLANs(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	names := map[int]string{}
	for _, v := range vs {
		names[v.No] = v.Name
	}
	if names[300] != "300(t) | Web front" || names[301] != "301(t) | Public" || names[100] != "100(App-100) | DMZ" {
		t.Errorf("%v", names)
	}
	// Zone DMZ: nhãn tự đặt bị bỏ.
	z1 := int64(1)
	if err := domain.UpdateVLAN(ctx, d, op, 1, domain.VLANSave{Title: "t", No: 100, ZoneID: &z1, Label: "abc"}); err != nil {
		t.Fatal(err)
	}
	var label *string
	if err := d.R.QueryRow(`SELECT label FROM vlans WHERE id = 1`).Scan(&label); err != nil || label != nil {
		t.Errorf("zone DMZ không giữ nhãn tự đặt: %v %v", err, label)
	}
}
