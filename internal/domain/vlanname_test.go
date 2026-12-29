package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Tên VLAN (quyết định 2026-12-29): bắt buộc, hiển thị "<số>(<tên>)", ghi lịch sử khi đổi.
func TestVLANTitle(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	op := audit.Actor{Name: "op"}

	for _, bad := range []string{"", "   ", "a | b"} {
		if _, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{No: 400, Public: true, Title: bad}); !isRule(err) {
			t.Errorf("tên %q phải bị chặn: %v", bad, err)
		}
	}
	id, err := domain.CreateVLAN(ctx, d, op, domain.VLANSave{No: 400, Public: true, Title: "  App   Web "})
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateVLAN(ctx, d, op, id, domain.VLANSave{No: 400, Public: true, Title: "App-Web-2"}); err != nil {
		t.Fatal(err)
	}
	vs, err := domain.ListVLANs(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.ID == id && (v.Title != "App-Web-2" || v.Name != "400(App-Web-2) | Public") {
			t.Errorf("VLAN: %+v", v)
		}
		if v.No == 100 && v.Name != "100(App-100) | DMZ" && v.Name != "100(App-100)" {
			t.Errorf("VLAN seed: %+v", v)
		}
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'vlan' AND object_id = ? AND new_value LIKE '%400(App-Web-2)%' AND old_value LIKE '%400(App Web)%'`, id); n != 1 {
		t.Errorf("đổi tên VLAN phải ghi lịch sử cũ → mới: %d", n)
	}
	if got := domain.VLANName(7, "Web", ""); got != "7(Web)" {
		t.Errorf("VLANName: %q", got)
	}
}
