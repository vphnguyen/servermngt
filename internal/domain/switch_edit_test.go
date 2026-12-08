package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Sửa switch: đổi tên (chặn trùng), đổi vị trí (chặn chồng U — quy tắc 10), giữ dây, ghi lịch sử.
func TestUpdateSwitch(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	if _, err := domain.UpdateSwitch(ctx, d, op, 2, domain.SwitchEdit{Name: "leaf-01", Members: []domain.Placement{{RackID: 2, UStart: 38}}}); !isRule(err) {
		t.Fatalf("trùng tên phải bị chặn: %v", err)
	}
	if _, err := domain.UpdateSwitch(ctx, d, op, 2, domain.SwitchEdit{Name: "MGMT-01", Members: []domain.Placement{{RackID: 2, UStart: 38}}}); !isRule(err) {
		t.Fatalf("không đổi gì phải báo: %v", err)
	}
	if _, err := domain.UpdateSwitch(ctx, d, op, 2, domain.SwitchEdit{Name: "MGMT-01", Members: nil}); !isRule(err) {
		t.Fatalf("thiếu vị trí member: %v", err)
	}
	imp, err := domain.PreviewUpdateSwitch(ctx, d, op, 2, domain.SwitchEdit{Name: "MGMT-01", Members: []domain.Placement{{RackID: 2, UStart: 40}}})
	if err != nil || !blocked(imp, "LEAF-01") {
		t.Fatalf("chồng U với LEAF-01: %v %+v", err, imp.Blocks)
	}
	// Dời LEAF-01 (đang có dây) sang U39 + đổi tên: dây giữ nguyên.
	imp, err = domain.UpdateSwitch(ctx, d, op, 1, domain.SwitchEdit{Name: "LEAF-01A", Members: []domain.Placement{{RackID: 2, UStart: 39}}})
	if err != nil || len(imp.Blocks) != 0 {
		t.Fatalf("sửa: %v %+v", err, imp.Blocks)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_members WHERE switch_id = 1 AND u_start = 39`); n != 1 {
		t.Error("vị trí chưa đổi")
	}
	if n := count(t, d, `SELECT count(*) FROM switches WHERE id = 1 AND name = 'LEAF-01A' AND name_is_temp = 0`); n != 1 {
		t.Error("tên chưa đổi")
	}
	if n := count(t, d, `SELECT count(*) FROM connections WHERE switch_port_id IN (1, 2)`); n != 2 {
		t.Errorf("dây phải giữ nguyên: %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'switch' AND action = 'Sửa switch'`); n != 1 {
		t.Errorf("lịch sử = %d", n)
	}
	if _, err := domain.UpdateSwitch(ctx, d, op, 99, domain.SwitchEdit{Name: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("switch không tồn tại: %v", err)
	}
}

// Xóa switch: chặn khi còn dây (quy tắc 9), xóa member + lỗ, ghi lịch sử.
func TestDeleteSwitch(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	if err := domain.DeleteSwitch(ctx, d, op, 1); !isRule(err) {
		t.Fatalf("switch còn dây phải bị chặn: %v", err)
	}
	if err := domain.DeleteSwitch(ctx, d, op, 2); err != nil {
		t.Fatalf("xóa: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_ports WHERE id IN (5, 6)`); n != 0 {
		t.Errorf("lỗ cắm còn %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_members WHERE switch_id = 2`); n != 0 {
		t.Errorf("member còn %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'switch' AND action = 'Xóa switch'`); n != 1 {
		t.Errorf("lịch sử = %d", n)
	}
	if err := domain.DeleteSwitch(ctx, d, op, 2); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("xóa lần 2: %v", err)
	}
}
