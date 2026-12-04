package domain_test

import (
	"context"
	"net/netip"
	"reflect"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func prefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func strs(ps []netip.Prefix) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.String())
	}
	return out
}

func TestFreeBlocks(t *testing.T) {
	cases := []struct {
		name     string
		parent   string
		children []string
		want     []string
	}{
		{"không có con", "10.0.0.0/24", nil, []string{"10.0.0.0/24"}},
		{"chia hết", "10.0.0.0/24", []string{"10.0.0.0/25", "10.0.0.128/25"}, []string{}},
		{"còn nửa sau", "10.0.0.0/24", []string{"10.0.0.0/25"}, []string{"10.0.0.128/25"}},
		{"lỗ giữa", "10.0.0.0/24", []string{"10.0.0.0/26", "10.0.0.128/25"}, []string{"10.0.0.64/26"}},
		{"khối lẻ", "10.0.0.0/24", []string{"10.0.0.8/29"},
			[]string{"10.0.0.0/29", "10.0.0.16/28", "10.0.0.32/27", "10.0.0.64/26", "10.0.0.128/25"}},
		{"con ngoài parent bị bỏ qua", "10.0.0.0/24", []string{"10.1.0.0/24"}, []string{"10.0.0.0/24"}},
		{"con lớn hơn parent", "10.0.0.0/24", []string{"10.0.0.0/16"}, []string{}},
	}
	for _, c := range cases {
		got := strs(domain.FreeBlocks(netip.MustParsePrefix(c.parent), prefixes(c.children...)))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, muốn %v", c.name, got, c.want)
		}
	}
}

func TestListRangesTreeAndUsage(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := d.W.Exec(`
		INSERT INTO ip_ranges(id, cidr, kind, link) VALUES (10, '10.0.0.0/23', 'Data', 'Parent');
		UPDATE ip_ranges SET parent_id = 10 WHERE id = 1;`); err != nil {
		t.Fatal(err)
	}
	rows, err := domain.ListRanges(context.Background(), d.R)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]domain.RangeRow{}
	var order []string
	for _, r := range rows {
		byID[r.ID] = r
		order = append(order, r.CIDR)
	}
	if order[0] != "10.0.0.0/23" || order[1] != "10.0.0.0/24" {
		t.Fatalf("thứ tự phải theo địa chỉ, range mẹ trước con: %v", order)
	}

	parent := byID[10]
	if parent.Size != 512 || parent.Allocated != 256 || !reflect.DeepEqual(parent.Free, []string{"10.0.1.0/24"}) {
		t.Fatalf("range mẹ sai: size=%d allocated=%d free=%v", parent.Size, parent.Allocated, parent.Free)
	}
	if parent.Assignable {
		t.Fatal("range mẹ không được cấp IP")
	}

	r1 := byID[1]
	if r1.Used != 2 || r1.Warnings != 1 || r1.Usable != 253 || !r1.Assignable || *r1.Cluster != "L03" || *r1.Zone != "Z1" {
		t.Fatalf("range 1 sai: %+v", r1)
	}
	if byID[3].Assignable || byID[4].Assignable {
		t.Fatal("range chưa gắn switch / không còn dùng không được cấp IP")
	}
	if len(byID[3].Free) != 0 {
		t.Fatal("range lá không có danh sách khối trống")
	}
}

func TestCurrentAndOverLimit(t *testing.T) {
	if got := domain.CurrentA(3400, 230); got != 14.8 {
		t.Errorf("CurrentA(3400, 230) = %v, muốn 14.8", got)
	}
	if got := domain.CurrentA(100, 0); got != 0 {
		t.Errorf("điện áp 0 phải trả 0, được %v", got)
	}
	if domain.OverLimit(4500, 4500) || !domain.OverLimit(4500.1, 4500) {
		t.Error("vượt ngưỡng là lớn hơn ngưỡng")
	}
}

func TestUnitsUsedCountsOverlapOnce(t *testing.T) {
	items := []domain.RackItem{
		{UStart: 1, UHeight: 4},
		{UStart: 3, UHeight: 2},  // chồng U3-4
		{UStart: 42, UHeight: 2}, // U42 tính, U43 ngoài rack 42U
	}
	if got := domain.UnitsUsed(42, items); got != 5 {
		t.Fatalf("UnitsUsed = %d, muốn 5 (U1-4 và U42)", got)
	}
}

func TestListRacks(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	racks, err := domain.ListRacks(context.Background(), d.R)
	if err != nil {
		t.Fatal(err)
	}
	if len(racks) != 2 {
		t.Fatalf("muốn 2 rack, được %d", len(racks))
	}
	f1, f12 := racks[0], racks[1]
	if f12.Code != "F12" || f12.Site != "HCM" || f12.Room != "L03_01" || f12.VoltageV != 230 {
		t.Fatalf("vị trí rack sai: %+v", f12)
	}
	// SN-A 4U (U4_7) + LEAF-01 U40 + MGMT-01 U38; SN-OLD đã thu hồi không tính.
	if len(f12.Items) != 3 || f12.UUsed != 6 {
		t.Fatalf("F12: %d thiết bị, %d U; muốn 3 và 6", len(f12.Items), f12.UUsed)
	}
	if f12.PowerW != 1120 || f12.CurrentA != 4.9 || f12.Over || f12.MissingPower != 0 {
		t.Fatalf("công suất F12 sai: %+v", f12)
	}
	var sna domain.RackItem
	for _, it := range f12.Items {
		if it.Type == "server" {
			sna = it
		}
	}
	if sna.Location != "L03_01.F12.U4_7" || sna.LocationShort != "L03_01.F12.U4(4)" || sna.IP != "10.0.0.10" || sna.IPMgmt != "" {
		t.Fatalf("thông tin server trong rack sai: %+v", sna)
	}
	if f1.PowerW != 0 || f1.MissingPower != 1 || f1.UUsed != 1 {
		t.Fatalf("F1 sai: power=%v missing=%d u=%d", f1.PowerW, f1.MissingPower, f1.UUsed)
	}

	if _, err := d.W.Exec(`UPDATE racks SET power_limit_w = 1000 WHERE id = 2;
		INSERT INTO ips(address, range_id, server_id) VALUES ('10.9.0.6', 2, 1), ('10.9.0.5', 2, 1), ('10.0.0.9', 1, 1);`); err != nil {
		t.Fatal(err)
	}
	racks, _ = domain.ListRacks(context.Background(), d.R)
	if !racks[1].Over {
		t.Fatal("F12 1120 W > 1000 W phải vượt ngưỡng")
	}
	for _, it := range racks[1].Items {
		if it.Type == "server" && (it.IP != "10.0.0.9" || it.IPMgmt != "10.9.0.5") {
			t.Fatalf("phải lấy IP nhỏ nhất theo giá trị số: %q / %q", it.IP, it.IPMgmt)
		}
	}
}
