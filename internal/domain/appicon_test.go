package domain_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestAppIcon(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	if _, ok, err := domain.GetAppIcon(ctx, d.R); err != nil || ok {
		t.Fatalf("mặc định phải chưa có icon: %v %v", ok, err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8"/></svg>`
	url := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	tag, err := domain.SetAppIcon(ctx, d, who, url)
	if err != nil || tag == "" {
		t.Fatalf("đặt icon: %q %v", tag, err)
	}
	ic, ok, err := domain.GetAppIcon(ctx, d.R)
	if err != nil || !ok || ic.Type != "image/svg+xml" || string(ic.Data) != svg || ic.Tag() != tag {
		t.Fatalf("đọc lại: %+v %v %v", ic, ok, err)
	}
	// đặt lại đúng icon cũ: không ghi thêm lịch sử
	if _, err := domain.SetAppIcon(ctx, d, who, url); err != nil {
		t.Fatal(err)
	}
	var hist int
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'settings'`).Scan(&hist)
	if hist != 1 {
		t.Fatalf("phải ghi 1 dòng lịch sử, được %d", hist)
	}

	var rule *domain.RuleError
	bad := []string{
		"không phải data url",
		"data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte("<b>x</b>")),
		"data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("không phải png")),
		"data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", domain.MaxAppIconBytes+1))),
	}
	for _, b := range bad {
		if _, err := domain.SetAppIcon(ctx, d, who, b); !errors.As(err, &rule) {
			t.Fatalf("phải chặn %.40q, được %v", b, err)
		}
	}

	if tag, err := domain.SetAppIcon(ctx, d, who, ""); err != nil || tag != "" {
		t.Fatalf("về mặc định: %q %v", tag, err)
	}
	if _, ok, _ := domain.GetAppIcon(ctx, d.R); ok {
		t.Fatal("rỗng phải về icon mặc định")
	}
}
