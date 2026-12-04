package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func ptr(v int64) *int64 { return &v }

// Phân bậc Site → Building → DC/Hall cho vị trí cụm switch.
// Seed: site 1 HCM → building 1 B1 → DC L03_01 (id 1) → rack F1, F12; switch LEAF-01 (cụm L03, id 1) và MGMT-01 (cụm MGMT, id 2) ở F12.
func TestClusterLocationHierarchy(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError
	save := func(id int64, p domain.LocationPick) error {
		return domain.UpdateCluster(ctx, d, who, id, domain.ClusterSave{Name: map[int64]string{1: "L03", 2: "MGMT"}[id], LocationPick: p})
	}

	// Thêm site 2 / building 2 và DC L04_01 (building 1).
	if _, err := d.W.Exec(`INSERT INTO sites(id, name) VALUES (2, 'HN'); INSERT INTO buildings(id, site_id, name) VALUES (2, 2, 'B2')`); err != nil {
		t.Fatal(err)
	}
	l04, err := domain.CreateRoom(ctx, d, who, domain.RoomInput{Code: "L04_01", Kind: "DC", BuildingID: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Cấp dưới phải thuộc cấp trên.
	if err := save(1, domain.LocationPick{SiteID: ptr(2), BuildingID: ptr(1)}); !errors.As(err, &rule) {
		t.Fatalf("building 1 không thuộc site 2 phải lỗi, được %v", err)
	}
	if err := save(1, domain.LocationPick{BuildingID: ptr(2), RoomID: ptr(1)}); !errors.As(err, &rule) {
		t.Fatalf("DC L03_01 không thuộc building 2 phải lỗi, được %v", err)
	}
	// Switch của cụm phải nằm trong vị trí khai báo.
	if err := save(1, domain.LocationPick{SiteID: ptr(1), BuildingID: ptr(1), RoomID: &l04}); !errors.As(err, &rule) {
		t.Fatalf("LEAF-01 ở L03_01, đặt cụm ở L04_01 phải lỗi, được %v", err)
	}
	if err := save(1, domain.LocationPick{SiteID: ptr(1), BuildingID: ptr(1), RoomID: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	if err := save(2, domain.LocationPick{SiteID: ptr(1)}); err != nil {
		t.Fatal(err)
	}

	// Chỉ lưu cấp thấp nhất; cấp trên suy ra.
	var site, bld, room *int64
	if err := d.R.QueryRow(`SELECT site_id, building_id, room_id FROM switch_clusters WHERE id = 1`).Scan(&site, &bld, &room); err != nil ||
		site != nil || bld != nil || room == nil || *room != 1 {
		t.Fatalf("cụm L03 phải chỉ lưu room_id = 1: %v %v %v (%v)", site, bld, room, err)
	}
	cls, err := domain.ListClusters(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cls {
		if c.Name == "L03" && (c.Site == nil || *c.Site != "HCM" || c.Building == nil || *c.Building != "B1" || c.Room == nil || *c.Room != "L03_01") {
			t.Fatalf("ListClusters L03 phải suy ra HCM / B1 / L03_01: %+v", c)
		}
		if c.Name == "MGMT" && (c.Site == nil || *c.Site != "HCM" || c.Building != nil || c.Room != nil) {
			t.Fatalf("ListClusters MGMT chỉ có site HCM: %+v", c)
		}
	}

	// Chuyển rack F12 (có switch của L03) sang L04_01: chặn; chuyển building 1 sang site 2: chặn (MGMT ở site 1).
	if err := domain.UpdateRack(ctx, d, who, 2, domain.RackUpdate{Code: "F12", RoomID: l04, UCount: 42}); !errors.As(err, &rule) {
		t.Fatalf("chuyển rack ra ngoài vị trí cụm phải lỗi, được %v", err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, 1, domain.BuildingUpdate{Name: "B1", SiteID: 2}); !errors.As(err, &rule) {
		t.Fatalf("chuyển building ra ngoài site của cụm phải lỗi, được %v", err)
	}
	// Đổi DC/Hall L03_01 sang building 2 (site 2): chặn.
	if err := domain.UpdateRoom(ctx, d, who, 1, domain.RoomInput{Code: "L03_01", Kind: "DC", BuildingID: 2}); !errors.As(err, &rule) {
		t.Fatalf("chuyển DC/Hall ra ngoài vị trí cụm phải lỗi, được %v", err)
	}

	// Xóa vị trí đang là vị trí của cụm: chặn.
	if err := save(1, domain.LocationPick{RoomID: &l04}); !errors.As(err, &rule) {
		t.Fatal("vẫn phải chặn L04_01")
	}
	if _, err := d.W.Exec(`UPDATE switch_clusters SET site_id = NULL, building_id = NULL, room_id = ? WHERE id = 2`, l04); err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(`DELETE FROM switch_members WHERE switch_id = 2`); err != nil {
		t.Fatal(err)
	}
	if err := domain.DeleteRoom(ctx, d, who, l04); !errors.As(err, &rule) {
		t.Fatalf("xóa DC/Hall đang là vị trí cụm phải lỗi, được %v", err)
	}
	if err := domain.DeleteSite(ctx, d, who, 2); err != nil {
		t.Fatalf("site 2 không là vị trí cụm nào, xóa được: %v", err)
	}
}
