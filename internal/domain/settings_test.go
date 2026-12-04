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

func TestUpdateSiteAndBuilding(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	var rule *domain.RuleError
	for _, bad := range []domain.SiteUpdate{
		{Name: "  ", VoltageV: 230},
		{Name: "HN", VoltageV: 0},
		{Name: "HN", VoltageV: 1000},
	} {
		if err := domain.UpdateSite(ctx, d, who, 1, bad); !errors.As(err, &rule) {
			t.Errorf("UpdateSite(%+v) phải lỗi nhập liệu, được %v", bad, err)
		}
	}
	if err := domain.UpdateSite(ctx, d, who, 99, domain.SiteUpdate{Name: "X", VoltageV: 230}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("site không tồn tại: %v", err)
	}
	if err := domain.UpdateSite(ctx, d, who, 1, domain.SiteUpdate{Name: " Hồ Chí Minh ", VoltageV: 220}); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 1, domain.BuildingUpdate{Name: "Tòa A"}); err != nil {
		t.Fatal(err)
	}

	sites, err := domain.ListSites(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	s := sites[0]
	if s.Name != "Hồ Chí Minh" || s.VoltageV != 220 || len(s.Buildings) != 1 || s.Buildings[0].Name != "Tòa A" || s.Buildings[0].RackCount != 2 {
		t.Fatalf("ListSites sai: %+v", sites)
	}

	// Điện áp mới đổi dòng điện của rack: 1120 W / 220 V = 5.1 A.
	racks, _ := domain.ListRacks(ctx, d.R)
	if racks[1].CurrentA != 5.1 || racks[1].Site != "Hồ Chí Minh" {
		t.Fatalf("rack chưa theo site mới: %+v", racks[1])
	}

	var n int
	var oldV, newV string
	if err := d.R.QueryRow(`SELECT count(*), max(old_value), max(new_value) FROM history WHERE object_type = 'site'`).Scan(&n, &oldV, &newV); err != nil || n != 1 {
		t.Fatalf("phải có 1 dòng history site, được %d (%v)", n, err)
	}
	if !strings.Contains(oldV, "HCM") || !strings.Contains(newV, "Hồ Chí Minh") {
		t.Fatalf("history site sai: %s → %s", oldV, newV)
	}

	// Lưu lại y nguyên: không ghi history thừa.
	if err := domain.UpdateBuilding(ctx, d, who, 1, domain.BuildingUpdate{Name: "Tòa A"}); err != nil {
		t.Fatal(err)
	}
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'building'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("history building phải là 1, được %d", n)
	}

	// Trùng tên building trong cùng site bị chặn.
	if _, err := d.W.Exec(`INSERT INTO buildings(id, site_id, name) VALUES (2, 1, 'B2')`); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 2, domain.BuildingUpdate{Name: "Tòa A"}); !errors.As(err, &rule) {
		t.Fatalf("trùng tên building phải lỗi, được %v", err)
	}

	// Chuyển building sang site khác: rack theo điện áp site mới; trùng tên ở site đích bị chặn.
	if _, err := d.W.Exec(`INSERT INTO sites(id, name, voltage_v) VALUES (2, 'HN', 110)`); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 2, domain.BuildingUpdate{Name: "B2", SiteID: 99}); !errors.As(err, &rule) {
		t.Fatalf("site không tồn tại phải lỗi, được %v", err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 2, domain.BuildingUpdate{Name: "Tòa A", SiteID: 2}); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 1, domain.BuildingUpdate{Name: "Tòa A", SiteID: 2}); !errors.As(err, &rule) {
		t.Fatalf("trùng tên ở site đích phải lỗi, được %v", err)
	}
	var site int64
	var newV2 string
	if err := d.R.QueryRow(`SELECT site_id FROM buildings WHERE id = 2`).Scan(&site); err != nil || site != 2 {
		t.Fatalf("building 2 phải ở site 2, được %d (%v)", site, err)
	}
	if err := d.R.QueryRow(`SELECT new_value FROM history WHERE object_type = 'building' AND object_id = 2 ORDER BY id DESC LIMIT 1`).Scan(&newV2); err != nil || !strings.Contains(newV2, "HN") {
		t.Fatalf("history chuyển site sai: %q (%v)", newV2, err)
	}

	// Building mặc định không chuyển site được.
	if _, err := d.W.Exec(`UPDATE buildings SET is_default = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 1, domain.BuildingUpdate{Name: "Tòa A", SiteID: 2}); !errors.As(err, &rule) {
		t.Fatalf("building mặc định chuyển site phải lỗi, được %v", err)
	}
}
