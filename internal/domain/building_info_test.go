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

// Building có địa chỉ, mô tả; nơi khác hiển thị "Tên (Mô tả)". Server có building và vị trí switch của từng port.
func TestBuildingInfoAndServerLabels(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	servers, err := domain.ListServers(ctx, d.R)
	if err != nil || len(servers) == 0 {
		t.Fatalf("ListServers: %v", err)
	}
	s := servers[0]
	if s.BuildingID == nil || s.Building == "" {
		t.Fatalf("server phải có building: %+v", s)
	}
	var bName string
	d.R.QueryRow(`SELECT name FROM buildings WHERE id = ?`, *s.BuildingID).Scan(&bName)

	var rule *domain.RuleError
	if err := domain.UpdateBuilding(ctx, d, who, *s.BuildingID, domain.BuildingUpdate{Name: bName, Description: strp(strings.Repeat("x", 101))}); !errors.As(err, &rule) {
		t.Fatalf("mô tả quá dài phải bị chặn, được %v", err)
	}
	if err := domain.UpdateBuilding(ctx, d, who, *s.BuildingID, domain.BuildingUpdate{
		Name: bName, Address: strp(" 123 Lê Lợi "), Description: strp(" Tòa A "),
	}); err != nil {
		t.Fatal(err)
	}
	want := bName + " (Tòa A)"
	sites, _ := domain.ListSites(ctx, d.R)
	found := false
	for _, st := range sites {
		for _, b := range st.Buildings {
			if b.ID == *s.BuildingID {
				found = b.Label == want && b.Address != nil && *b.Address == "123 Lê Lợi"
			}
		}
	}
	if !found {
		t.Fatalf("building phải có nhãn %q và địa chỉ", want)
	}
	racks, _ := domain.ListRacks(ctx, d.R)
	if len(racks) == 0 || racks[0].Building == "" {
		t.Fatal("rack phải có building")
	}
	servers, _ = domain.ListServers(ctx, d.R)
	if servers[0].Building != want {
		t.Fatalf("server building = %q, muốn %q", servers[0].Building, want)
	}
	cabled := 0
	for _, sv := range servers {
		for _, p := range sv.Ports {
			if p.SwitchPortID != nil {
				cabled++
				if p.SwitchLocation == "" || p.SwitchLocationShort == "" || p.SwitchBuildingName == "" {
					t.Fatalf("port %s đã cắm phải có vị trí switch", p.Name)
				}
			}
		}
	}
	if cabled == 0 {
		t.Fatal("dữ liệu mẫu phải có port đã cắm")
	}
	// Bỏ mô tả → nhãn chỉ còn tên.
	if err := domain.UpdateBuilding(ctx, d, who, *s.BuildingID, domain.BuildingUpdate{Name: bName, Description: strp("")}); err != nil {
		t.Fatal(err)
	}
	servers, _ = domain.ListServers(ctx, d.R)
	if servers[0].Building != bName {
		t.Fatalf("không mô tả: %q", servers[0].Building)
	}
}

func TestBuildingNameOnRows(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	servers, err := domain.ListServers(ctx, d.R)
	if err != nil || servers[0].BuildingName == "" {
		t.Fatalf("server phải có buildingName: %v", err)
	}
	sws, err := domain.ListSwitches(ctx, d.R)
	if err != nil || sws[0].BuildingName == "" {
		t.Fatalf("switch phải có buildingName: %v", err)
	}
}
