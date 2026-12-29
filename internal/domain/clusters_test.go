package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Cụm switch: thông tin tổng hợp, thêm / đổi tên / ghi chú, xóa chỉ khi không còn switch và subnet.
func TestClusters(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	cs, err := domain.ListClusters(ctx, d.R)
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %+v", err, cs)
	}
	l03 := cs[0]
	if l03.Name != "L03" || l03.SwitchCount != 1 || l03.Subnets != 2 || l03.IPsUsed != 2 || len(l03.Rooms) != 1 {
		t.Errorf("thông tin cụm L03: %+v", l03)
	}

	for _, bad := range []string{"", "l03", "Anycast", "A,B"} {
		if _, err := domain.CreateCluster(ctx, d, op, domain.ClusterSave{Name: bad}); !isRule(err) {
			t.Errorf("tên %q phải bị chặn: %v", bad, err)
		}
	}
	id, err := domain.CreateCluster(ctx, d, op, domain.ClusterSave{Name: " L05 ", Note: "Hall 5"})
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateCluster(ctx, d, op, id, domain.ClusterSave{Name: "MGMT"}); !isRule(err) {
		t.Errorf("đổi trùng tên: %v", err)
	}
	if err := domain.UpdateCluster(ctx, d, op, 1, domain.ClusterSave{Name: "L03-A", Note: "Leaf hàng F"}); err != nil {
		t.Fatal(err)
	}
	// Đổi tên cụm: subnet gắn cụm hiện tên mới.
	rs, _ := domain.ListRanges(ctx, d.R)
	for _, r := range rs {
		if r.ID == 1 && (r.Cluster == nil || *r.Cluster != "L03-A") {
			t.Errorf("subnet phải theo tên cụm mới: %+v", r.Cluster)
		}
	}
	if err := domain.DeleteCluster(ctx, d, op, 1); !isRule(err) {
		t.Errorf("cụm còn switch/subnet phải bị chặn: %v", err)
	}
	if err := domain.DeleteCluster(ctx, d, op, id); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'cluster'`); n != 3 {
		t.Errorf("lịch sử: %d", n)
	}
}

// Subnet MGMT không bắt buộc VLAN / zone; subnet Data gắn cụm thì bắt buộc.
func TestMgmtSubnetNoVLAN(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.80.0.0/24", Kind: "Mgmt", Link: "MGMT"}}); err != nil {
		t.Fatalf("MGMT không VLAN phải được: %v", err)
	}
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.81.0.0/24", Kind: "Data", Link: "L03"}}); !isRule(err) {
		t.Errorf("Data gắn cụm không VLAN phải bị chặn: %v", err)
	}
}

// VLAN Local: như Public, zone tùy chọn (được cả zone DMZ); không vừa Public vừa Local.
func TestVLANLocal(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	z := int64(1)
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 310, Public: true, Local: true}); !isRule(err) {
		t.Errorf("vừa Public vừa Local phải bị chặn: %v", err)
	}
	// Local: zone tùy chọn, chọn được cả zone DMZ (Z1); nhãn vẫn là Local.
	lz, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 311, Local: true, ZoneID: &z})
	if err != nil {
		t.Fatalf("Local + zone DMZ phải được: %v", err)
	}
	id, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 310, Local: true, Label: "x"})
	if err != nil {
		t.Fatal(err)
	}
	vs, _ := domain.ListVLANs(ctx, d.R)
	for _, v := range vs {
		if v.ID == id && (v.Name != "310(t) | Local" || v.ZoneID != nil || !v.Local || v.Label != nil) {
			t.Errorf("VLAN Local: %+v", v)
		}
		if v.ID == lz && (v.Name != "311(t) | Local" || v.ZoneID == nil || *v.ZoneID != z) {
			t.Errorf("VLAN Local có zone: %+v", v)
		}
	}
	// Subnet thuộc VLAN Local: không zone, tên VLAN có nhãn Local.
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.90.0.0/24", Kind: "Data", Link: "L03", VLAN: "310"}}); err != nil {
		t.Fatal(err)
	}
	rs, _ := domain.ListRanges(ctx, d.R)
	for _, r := range rs {
		if r.CIDR == "10.90.0.0/24" && (r.VLAN == nil || *r.VLAN != "310(t) | Local" || r.Zone != nil) {
			t.Errorf("subnet VLAN Local: %v %v", r.VLAN, r.Zone)
		}
	}
	// Đổi sang thuộc zone: subnet lấy zone theo VLAN.
	if err := domain.UpdateVLAN(ctx, d, op, id, domain.VLANSave{Title: "t", No: 310, ZoneID: &z}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE cidr = '10.90.0.0/24' AND zone_id = 1`); n != 1 {
		t.Error("subnet phải theo zone mới của VLAN")
	}
}
