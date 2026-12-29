package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Cây range chỉ 1 cấp (quyết định 2026-12-29): range gốc → range con, range con không có con.
func TestRangeTreeOneLevel(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}
	mgmt := func(cidr, parent, link string) domain.ImportResult {
		t.Helper()
		if link == "" {
			link = domain.LinkTextUnlinked
		}
		res, err := domain.SaveRanges(ctx, d, who, []domain.ImportRange{{CIDR: cidr, Kind: "Mgmt", Link: link, Parent: parent}})
		if err != nil && !isRule(err) {
			t.Fatal(err)
		}
		return res
	}
	oneLevelErr := func(res domain.ImportResult) bool {
		return res.Ranges.Errors == 1 && len(res.Rows) == 1 && len(res.Rows[0].Errors) > 0 &&
			strings.Contains(strings.Join(res.Rows[0].Errors, "; "), "chỉ 1 cấp")
	}

	if res := mgmt("10.70.0.0/16", "", ""); res.Ranges.Errors != 0 {
		t.Fatalf("range gốc: %+v", res.Rows)
	}
	if res := mgmt("10.70.1.0/24", "", ""); res.Ranges.Errors != 0 {
		t.Fatalf("range con (tự chọn dải mẹ): %+v", res.Rows)
	}
	if res := mgmt("10.70.1.0/26", "", ""); !oneLevelErr(res) {
		t.Fatalf("range nằm trong range con phải bị chặn: %+v", res.Rows)
	}
	if res := mgmt("10.70.1.64/26", "10.70.1.0/24", ""); !oneLevelErr(res) {
		t.Fatalf("chọn dải mẹ là range con phải bị chặn: %+v", res.Rows)
	}
	if res := mgmt("10.70.1.128/26", "10.70.0.0/16", ""); !oneLevelErr(res) {
		t.Fatalf("chọn dải mẹ gốc nhưng nằm trong range con phải bị chặn: %+v", res.Rows)
	}
	if res := mgmt("10.70.0.0/20", "", ""); !oneLevelErr(res) {
		t.Fatalf("range chen giữa gốc và con (thành 3 cấp) phải bị chặn: %+v", res.Rows)
	}
	if res := mgmt("10.70.2.0/24", "", domain.LinkTextParent); !oneLevelErr(res) {
		t.Fatalf("Master Subnet nằm trong range khác phải bị chặn: %+v", res.Rows)
	}
	// Range gốc đã có con không làm con của range mới bao ngoài.
	if res := mgmt("10.64.0.0/10", "", ""); !oneLevelErr(res) {
		t.Fatalf("range mới chứa range đã có con phải bị chặn: %+v", res.Rows)
	}

	var child int64
	if err := d.R.QueryRow(`SELECT id FROM ip_ranges WHERE cidr = '10.70.1.0/24'`).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.SplitRange(ctx, d, who, child, domain.SplitReq{Bits: 25, Group: true}); err == nil || !isRule(err) {
		t.Fatalf("chia range con giữ làm Master Subnet phải bị chặn: %v", err)
	}
	res, err := domain.SplitRange(ctx, d, who, child, domain.SplitReq{Bits: 25})
	if err != nil || len(res.Subnets) != 2 {
		t.Fatalf("chia range con thay bằng subnet mới (cùng dải mẹ) phải được: %v %+v", err, res)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM ip_ranges c JOIN ip_ranges p ON p.id = c.parent_id WHERE p.parent_id IS NOT NULL`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("không được có range cấp 3: %d %v", n, err)
	}
}
