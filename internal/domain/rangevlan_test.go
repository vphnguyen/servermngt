package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Bỏ VLAN của subnet Data đang gắn cụm: chặn, và chỉ cách làm Master Subnet; đổi sang Master Subnet thì bỏ VLAN được.
func TestClearVLANOfClusterSubnet(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}

	res, err := domain.PreviewSaveRanges(ctx, d, who, []domain.ImportRange{{CIDR: "10.2.0.0/29", VLAN: domain.ClearMark}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || len(res.Rows[0].Errors) != 1 ||
		!strings.Contains(res.Rows[0].Errors[0], "L03") || !strings.Contains(res.Rows[0].Errors[0], "Master Subnet") {
		t.Fatalf("lỗi phải nêu cụm L03 và cách đổi sang Master Subnet: %+v", res.Rows)
	}

	res, err = domain.PreviewSaveRanges(ctx, d, who, []domain.ImportRange{{CIDR: "10.2.0.0/29", VLAN: domain.ClearMark, Link: domain.LinkTextParent}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ranges.Errors != 0 {
		t.Fatalf("đổi sang Master Subnet + bỏ VLAN phải được: %+v", res.Rows)
	}
}

// Rà soát VLAN 2026-12-04: đổi Mgmt → Data phải có VLAN; subnet không VLAN (không phải Master Subnet) không có zone.
func TestVLANZoneRulesOnSave(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}
	save := func(rows ...domain.ImportRange) domain.ImportResult {
		t.Helper()
		res, _ := domain.SaveRanges(ctx, d, who, rows)
		return res
	}
	zoneOf := func(cidr string) string {
		var z *string
		d.R.QueryRow(`SELECT (SELECT name FROM zones WHERE id = zone_id) FROM ip_ranges WHERE cidr = ?`, cidr).Scan(&z)
		if z == nil {
			return ""
		}
		return *z
	}

	if res := save(domain.ImportRange{CIDR: "10.50.0.0/29", Kind: "Mgmt", Link: "MGMT"}); res.Ranges.Errors != 0 {
		t.Fatalf("Mgmt không VLAN phải được: %+v", res.Rows)
	}
	if res := save(domain.ImportRange{CIDR: "10.50.0.0/29", Kind: "Data"}); res.Ranges.Errors != 1 {
		t.Fatalf("đổi Mgmt → Data không VLAN phải lỗi: %+v", res.Rows)
	}
	if res := save(domain.ImportRange{CIDR: "10.51.0.0/29", Kind: "Mgmt", Link: "MGMT", Zone: "ZoneLa"}); res.Ranges.Errors != 1 {
		t.Fatalf("subnet không VLAN gõ zone phải lỗi: %+v", res.Rows)
	}
	var n int
	if d.R.QueryRow(`SELECT count(*) FROM zones WHERE name = 'ZoneLa'`).Scan(&n); n != 0 {
		t.Fatal("không được tự tạo zone ZoneLa")
	}

	if res := save(domain.ImportRange{CIDR: "10.52.0.0/29", Kind: "Mgmt", Link: "MGMT", VLAN: "100"}); res.Ranges.Errors != 0 || zoneOf("10.52.0.0/29") != "Z1" {
		t.Fatalf("Mgmt VLAN 100 phải có zone Z1: %+v", res.Rows)
	}
	if res := save(domain.ImportRange{CIDR: "10.52.0.0/29", VLAN: domain.ClearMark}); res.Ranges.Errors != 0 || zoneOf("10.52.0.0/29") != "" {
		t.Fatalf("bỏ VLAN của Mgmt phải bỏ zone theo: %+v, zone=%q", res.Rows, zoneOf("10.52.0.0/29"))
	}

	// Master Subnet không VLAN vẫn đặt zone riêng được.
	if res := save(domain.ImportRange{CIDR: "10.60.0.0/16", Kind: "Data", Link: domain.LinkTextParent, Zone: "Z1"}); res.Ranges.Errors != 0 || zoneOf("10.60.0.0/16") != "Z1" {
		t.Fatalf("Master Subnet đặt zone riêng phải được: %+v", res.Rows)
	}
}
