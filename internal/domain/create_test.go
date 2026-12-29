package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Thêm switch: trùng tên bị chặn, chồng U bị chặn (quy tắc 10), lưu tạo member + đủ lỗ + lịch sử.
func TestCreateSwitch(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	cl := int64(1)
	req := domain.SwitchCreate{Name: "leaf-01", ClusterID: &cl, ModelID: 1,
		Members: []domain.Placement{{RackID: 1, UStart: 20}}}

	if _, err := domain.PreviewCreateSwitch(ctx, d, op, req); !isRule(err) {
		t.Fatalf("trùng tên (không phân biệt hoa thường) phải bị chặn: %v", err)
	}
	req.Name = "LEAF-02"
	req.Members = []domain.Placement{{RackID: 2, UStart: 40}} // chồng LEAF-01
	imp, err := domain.PreviewCreateSwitch(ctx, d, op, req)
	if err != nil || !blocked(imp, "LEAF-01") {
		t.Fatalf("chồng U: %v %+v", err, imp.Blocks)
	}
	if _, err := domain.CreateSwitch(ctx, d, op, req); !isRule(err) {
		t.Fatalf("lưu khi bị chặn: %v", err)
	}
	req.Members = nil
	if _, err := domain.PreviewCreateSwitch(ctx, d, op, req); !isRule(err) {
		t.Fatalf("thiếu vị trí member: %v", err)
	}

	req.Members = []domain.Placement{{RackID: 1, UStart: 20}}
	imp, err = domain.CreateSwitch(ctx, d, op, req)
	if err != nil || len(imp.Blocks) != 0 {
		t.Fatalf("thêm switch: %v %+v", err, imp.Blocks)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_ports p JOIN switch_members m ON m.id = p.member_id
		JOIN switches s ON s.id = m.switch_id WHERE s.name = 'LEAF-02'`); n != 4 {
		t.Errorf("số lỗ = %d, muốn 4", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'switch' AND action = 'Thêm switch'`); n != 1 {
		t.Errorf("lịch sử = %d", n)
	}
}

// Thêm / sửa subnet trên web: cùng kiểm tra với import; Anycast không có zone.
func TestSaveRanges(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	res, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.5.0.0/24", Kind: "Data", Link: "L03", Zone: "Z1", VLAN: "100"}})
	if err != nil || res.Ranges.Created != 1 {
		t.Fatalf("thêm: %v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE action = 'Thêm range'`); n != 1 {
		t.Errorf("lịch sử thêm range (nhãn web, không có \"import Excel\") = %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'import'`); n != 0 {
		t.Errorf("sửa trên web không ghi dòng Import Excel: %d", n)
	}

	// Đổi sang Anycast không ghi zone → zone tự bỏ.
	res, err = domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.5.0.0/24", Link: "Anycast"}})
	if err != nil || res.Ranges.Updated != 1 {
		t.Fatalf("đổi Anycast: %v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE cidr = '10.5.0.0/24' AND link = 'Anycast' AND zone_id IS NULL`); n != 1 {
		t.Error("Anycast phải không có zone")
	}
	// Anycast + zone → lỗi dòng.
	res, err = domain.PreviewSaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.5.0.0/24", Zone: "Z1"}})
	if err != nil || res.Ranges.Errors != 1 || !strings.Contains(strings.Join(res.Rows[0].Errors, " "), "Anycast") {
		t.Fatalf("Anycast + zone: %v %+v", err, res)
	}
	// Range đang có IP không đổi cách gắn (giống import).
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.0.0.0/24", Link: "Chưa gắn"}}); !isRule(err) {
		t.Fatalf("range có IP đổi Gắn với: %v", err)
	}
	// Không có thay đổi → báo.
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.0.0.0/24"}}); !isRule(err) {
		t.Fatalf("không đổi gì: %v", err)
	}
}

// Danh mục VLAN: Public / Local (zone tùy chọn, Public không zone DMZ) hoặc thuộc zone; số không trùng; đổi zone → subnet đổi theo; xóa chặn khi còn subnet.
func TestVLANs(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	z1 := int64(1)

	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 200}); !isRule(err) {
		t.Errorf("không Public, không zone phải lỗi: %v", err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 100, Public: true}); !isRule(err) {
		t.Errorf("trùng số: %v", err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 5000, Public: true}); !isRule(err) {
		t.Errorf("số ngoài 1–4094: %v", err)
	}
	// Public: zone tùy chọn nhưng không được là zone DMZ (Z1 là DMZ).
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 200, Public: true, ZoneID: &z1}); !isRule(err) {
		t.Errorf("Public + zone DMZ phải bị chặn: %v", err)
	}
	web, err := domain.CreateZone(ctx, d, op, domain.ZoneSave{Name: "Web"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 200, Public: true, ZoneID: &web})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM vlans WHERE vlan_no = 200 AND is_public = 1 AND zone_id = ?`, web); n != 1 {
		t.Error("Public giữ zone không DMZ")
	}
	// Zone đang có VLAN Public: không đổi sang DMZ được.
	if err := domain.UpdateZone(ctx, d, op, web, domain.ZoneSave{Name: "Web", DMZ: true}); !isRule(err) {
		t.Errorf("zone có VLAN Public đổi sang DMZ phải bị chặn: %v", err)
	}
	if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{Title: "t", No: 201, Public: true}); err != nil {
		t.Errorf("Public không zone vẫn được: %v", err)
	}

	// VLAN 100 (Z1) → Public: subnet 1, 4 mất zone.
	if err := domain.UpdateVLAN(ctx, d, op, 1, domain.VLANSave{Title: "t", No: 100, Public: true}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE vlan_id = 1 AND zone_id IS NULL`); n != 2 {
		t.Errorf("subnet phải đổi zone theo VLAN: %d", n)
	}
	vs, err := domain.ListVLANs(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 4 || vs[0].Name != "100(t) | Public" || vs[0].Subnets != 2 || vs[0].Used != 2 {
		t.Errorf("danh sách: %+v", vs)
	}
	if err := domain.DeleteVLAN(ctx, d, op, 1); !isRule(err) {
		t.Errorf("xóa VLAN còn subnet: %v", err)
	}
	if err := domain.DeleteVLAN(ctx, d, op, id); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'vlan'`); n != 4 {
		t.Errorf("lịch sử VLAN = %d", n)
	}
	for in, want := range map[string]int{"200": 200, "vlan-200": 200, "VLAN 205": 205, "vlan-200(public)": 200, "DMZ-Zone-4 (vlan-104)": 104, "vlan-204 | Public": 204, "vlan-7 | Web": 7, "204(App-Web)": 204, "204(vlan-999 mgmt) | Public": 204, " 12 (x)": 12} {
		if n, ok := domain.ParseVLANNo(in); !ok || n != want {
			t.Errorf("ParseVLANNo(%q) = %d %v", in, n, ok)
		}
	}
	for _, in := range []string{"", "abc", "vlan-0", "5000"} {
		if _, ok := domain.ParseVLANNo(in); ok {
			t.Errorf("ParseVLANNo(%q) phải lỗi", in)
		}
	}
}

// Model 2 member thêm trên web: tạo 2 switch riêng (mỗi switch 1 member), tên theo chỉ số hoặc theo U.
func TestCreateSwitchSplit(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := d.W.ExecContext(ctx, `INSERT INTO switch_models(id, name, ports, member_count, u_height) VALUES (9, 'PAIR-4', 4, 2, 1)`); err != nil {
		t.Fatal(err)
	}
	cl := int64(1)
	req := domain.SwitchCreate{Name: "EPZ-DC10-G7", ClusterID: &cl, ModelID: 9,
		Members: []domain.Placement{{RackID: 1, UStart: 12}, {RackID: 1, UStart: 12}}}
	imp, err := domain.PreviewCreateSwitch(ctx, d, op, req)
	if err != nil || !blocked(imp, "") {
		t.Fatalf("hai switch chồng U phải bị chặn: %v %+v", err, imp.Blocks)
	}
	req.NameBy = "unit"
	if _, err := domain.PreviewCreateSwitch(ctx, d, op, req); !isRule(err) {
		t.Fatalf("theo U, cùng U bắt đầu → trùng tên: %v", err)
	}

	req.NameBy = "index"
	req.Members[1].UStart = 14
	if _, err := domain.CreateSwitch(ctx, d, op, req); err != nil {
		t.Fatalf("thêm theo chỉ số: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM switches s JOIN switch_members m ON m.switch_id = s.id
		WHERE s.model_id = 9 AND ((s.name = 'EPZ-DC10-G7-01' AND m.member_no = 0) OR (s.name = 'EPZ-DC10-G7-02' AND m.member_no = 1))`); n != 2 {
		t.Errorf("-01 phải là member 0 (0/0/n), -02 là member 1 (1/0/n): %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_ports p JOIN switch_members m ON m.id = p.member_id
		JOIN switches s ON s.id = m.switch_id WHERE s.name = 'EPZ-DC10-G7-02'`); n != 4 {
		t.Errorf("số lỗ = %d, muốn 4", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'switch' AND action = 'Thêm switch'`); n != 2 {
		t.Errorf("lịch sử = %d", n)
	}

	req.Name, req.NameBy = "EPZ-DC10-G8", "unit"
	req.Members = []domain.Placement{{RackID: 1, UStart: 20}, {RackID: 2, UStart: 22}}
	if _, err := domain.CreateSwitch(ctx, d, op, req); err != nil {
		t.Fatalf("thêm theo U: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM switches WHERE name IN ('EPZ-DC10-G8-U20', 'EPZ-DC10-G8-U22')`); n != 2 {
		t.Errorf("tên theo U = %d", n)
	}
}
