package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Đổi serial: chặn trống / trùng (không phân biệt hoa thường), TMP- là serial tạm, ghi lịch sử.
func TestRenameServer(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if err := domain.RenameServer(ctx, d, op, 1, "  "); !isRule(err) {
		t.Fatalf("serial trống: %v", err)
	}
	var dup string
	if err := d.R.QueryRow(`SELECT upper(serial) FROM servers WHERE id <> 1 LIMIT 1`).Scan(&dup); err != nil {
		t.Fatal(err)
	}
	if err := domain.RenameServer(ctx, d, op, 1, dup); !isRule(err) {
		t.Fatalf("trùng serial phải bị chặn: %v", err)
	}
	if err := domain.RenameServer(ctx, d, op, 1, "TMP-abc"); err != nil {
		t.Fatalf("đổi serial: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 1 AND serial = 'TMP-abc' AND serial_is_temp = 1`); n != 1 {
		t.Error("serial / cờ tạm chưa đổi")
	}
	if err := domain.RenameServer(ctx, d, op, 1, "SN-REAL"); err != nil {
		t.Fatalf("đổi serial thật: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 1 AND serial_is_temp = 0`); n != 1 {
		t.Error("serial thật phải bỏ cờ tạm")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'server' AND action = 'Đổi serial'`); n != 2 {
		t.Errorf("lịch sử = %d", n)
	}
	if err := domain.RenameServer(ctx, d, op, 999, "X"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("server không tồn tại: %v", err)
	}
}

// Xóa server: xóa IP + dây, ghi lịch sử danh sách IP / dây.
func TestDeleteServer(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if n := count(t, d, `SELECT count(*) FROM connections WHERE server_id = 1`); n == 0 {
		t.Fatal("seed: server 1 phải có dây")
	}
	if err := domain.DeleteServer(ctx, d, op, 1); err != nil {
		t.Fatalf("xóa: %v", err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM servers WHERE id = 1`:                0,
		`SELECT count(*) FROM connections WHERE server_id = 1`:     0,
		`SELECT count(*) FROM ips WHERE server_id = 1`:             0,
		`SELECT count(*) FROM history WHERE action = 'Xóa server'`: 1,
	} {
		if n := count(t, d, q); n != want {
			t.Errorf("%s = %d, muốn %d", q, n, want)
		}
	}
	if err := domain.DeleteServer(ctx, d, op, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("xóa lần 2: %v", err)
	}
}
