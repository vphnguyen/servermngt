package domain_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestParseRackNumbers(t *testing.T) {
	ok := []struct {
		in   string
		want []string
	}{
		{"1,3,5", []string{"1", "3", "5"}},
		{"3-6", []string{"3", "4", "5", "6"}},
		{" 1, 4-6 ; 9 ", []string{"1", "4", "5", "6", "9"}},
		{"3 - 5", []string{"3", "4", "5"}},
		{"3- 4, 7 -8", []string{"3", "4", "7", "8"}},
		{"01-03", []string{"01", "02", "03"}},
		{"1-3,2,3", []string{"1", "2", "3"}},
	}
	for _, c := range ok {
		got, err := domain.ParseRackNumbers(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseRackNumbers(%q) = %v, %v; muốn %v", c.in, got, err, c.want)
		}
	}
	var rule *domain.RuleError
	for _, bad := range []string{"", " , ", "a", "5-3", "1-", "1-2-3", "-2", "1.5", "0-500"} {
		if _, err := domain.ParseRackNumbers(bad); !errors.As(err, &rule) {
			t.Errorf("ParseRackNumbers(%q) phải lỗi nhập liệu, được %v", bad, err)
		}
	}
}

func TestRoomCRUD(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError

	for _, bad := range []domain.RoomInput{
		{Code: " ", Kind: "DC", BuildingID: 1},
		{Code: "L03 02", Kind: "DC", BuildingID: 1},
		{Code: "L03.02", Kind: "DC", BuildingID: 1},
		{Code: "L03_02", Kind: "Phòng", BuildingID: 1},
		{Code: "L03_02", Kind: "DC", BuildingID: 99},
		{Code: "L03_01", Kind: "DC", BuildingID: 1}, // trùng mã
	} {
		if _, err := domain.CreateRoom(ctx, d, who, bad); !errors.As(err, &rule) {
			t.Errorf("CreateRoom(%+v) phải lỗi nhập liệu, được %v", bad, err)
		}
	}
	id, err := domain.CreateRoom(ctx, d, who, domain.RoomInput{Code: " H1 ", Kind: "Hall", BuildingID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.UpdateRoom(ctx, d, who, id, domain.RoomInput{Code: "L03_01", Kind: "Hall", BuildingID: 1}); !errors.As(err, &rule) {
		t.Fatalf("đổi sang mã trùng phải lỗi, được %v", err)
	}
	if err := domain.UpdateRoom(ctx, d, who, id, domain.RoomInput{Code: "H2", Kind: "DC", BuildingID: 1}); err != nil {
		t.Fatal(err)
	}
	rooms, err := domain.ListRooms(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	if len(rooms) != 2 || rooms[0].Code != "H2" || rooms[0].Kind != "DC" || rooms[1].RackCount != 2 || rooms[1].ServerCount != 2 {
		t.Fatalf("ListRooms sai: %+v", rooms)
	}
	// Còn rack: chặn xóa. Phòng trống: xóa được.
	if err := domain.DeleteRoom(ctx, d, who, 1); !errors.As(err, &rule) {
		t.Fatalf("xóa DC còn rack phải lỗi, được %v", err)
	}
	if err := domain.DeleteRoom(ctx, d, who, id); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'room'`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("history room phải 3 dòng (thêm, sửa, xóa), được %d (%v)", n, err)
	}
}

func TestRackBulkUpdateDelete(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError

	if _, err := domain.CreateRacks(ctx, d, who, domain.RackBulkCreate{RoomID: 99, Prefix: "F", Numbers: "1"}); !errors.As(err, &rule) {
		t.Fatalf("DC/Hall không tồn tại phải lỗi, được %v", err)
	}
	if _, err := domain.CreateRacks(ctx, d, who, domain.RackBulkCreate{RoomID: 1, Prefix: "F", Numbers: "1", UCount: 99}); !errors.As(err, &rule) {
		t.Fatalf("số U sai phải lỗi, được %v", err)
	}
	res, err := domain.CreateRacks(ctx, d, who, domain.RackBulkCreate{RoomID: 1, Prefix: " F ", Numbers: "1,10-12"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Created, []string{"F10", "F11"}) || !reflect.DeepEqual(res.Skipped, []string{"F1", "F12"}) {
		t.Fatalf("CreateRacks sai: %+v", res)
	}
	racks, err := domain.ListRackRows(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]domain.RackRow{}
	for _, r := range racks {
		byCode[r.Code] = r
	}
	if len(racks) != 4 || byCode["F10"].UCount != domain.DefaultRackU || byCode["F10"].PowerLimitW != domain.DefaultRackLimitW {
		t.Fatalf("rack mới sai: %+v", racks)
	}
	// F12: server U4–7, switch U38, U40 → U cao nhất 40; 2 switch.
	if f12 := byCode["F12"]; f12.MaxUsedU != 40 || f12.ServerCount != 1 || f12.SwitchCount != 2 {
		t.Fatalf("F12 sai: %+v", f12)
	}

	f12 := byCode["F12"]
	if err := domain.UpdateRack(ctx, d, who, f12.ID, domain.RackUpdate{Code: "F12", UCount: 39}); !errors.As(err, &rule) {
		t.Fatalf("giảm số U dưới thiết bị phải lỗi, được %v", err)
	}
	if err := domain.UpdateRack(ctx, d, who, f12.ID, domain.RackUpdate{Code: "F10", UCount: 42}); !errors.As(err, &rule) {
		t.Fatalf("trùng mã rack phải lỗi, được %v", err)
	}
	if err := domain.UpdateRack(ctx, d, who, f12.ID, domain.RackUpdate{Code: "F13", UCount: 40, PowerLimitW: 6000}); err != nil {
		t.Fatal(err)
	}
	var code string
	var u int
	var w float64
	if err := d.R.QueryRow(`SELECT code, u_count, power_limit_w FROM racks WHERE id = ?`, f12.ID).Scan(&code, &u, &w); err != nil || code != "F13" || u != 40 || w != 6000 {
		t.Fatalf("UpdateRack chưa lưu: %s %d %v (%v)", code, u, w, err)
	}

	if err := domain.DeleteRack(ctx, d, who, f12.ID); !errors.As(err, &rule) {
		t.Fatalf("xóa rack còn thiết bị phải lỗi, được %v", err)
	}
	if err := domain.DeleteRack(ctx, d, who, byCode["F10"].ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'rack'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("history rack phải 4 dòng (2 thêm, 1 sửa, 1 xóa), được %d (%v)", n, err)
	}
}
