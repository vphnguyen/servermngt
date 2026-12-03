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
	req := domain.SwitchCreate{Name: "leaf-01", ClusterID: &cl, Kind: "LEAF", ModelID: 1,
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
