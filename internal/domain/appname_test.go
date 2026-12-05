package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestAppName(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	if n, err := domain.GetAppName(ctx, d.R); err != nil || n != domain.DefaultAppName {
		t.Fatalf("mặc định: %q %v", n, err)
	}
	if n, err := domain.SetAppName(ctx, d, who, "  IPAM   FPT  "); err != nil || n != "IPAM FPT" {
		t.Fatalf("đổi tên: %q %v", n, err)
	}
	if n, _ := domain.GetAppName(ctx, d.R); n != "IPAM FPT" {
		t.Fatalf("đọc lại: %q", n)
	}
	var hist int
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'settings'`).Scan(&hist)
	if hist != 1 {
		t.Fatalf("phải ghi 1 dòng lịch sử, được %d", hist)
	}
	var rule *domain.RuleError
	if _, err := domain.SetAppName(ctx, d, who, strings.Repeat("x", 41)); !errors.As(err, &rule) {
		t.Fatalf("tên quá dài phải bị chặn, được %v", err)
	}
	if n, _ := domain.SetAppName(ctx, d, who, " "); n != domain.DefaultAppName {
		t.Fatalf("rỗng phải về mặc định, được %q", n)
	}
}
