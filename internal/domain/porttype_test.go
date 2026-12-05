package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func strp(s string) *string { return &s }

// Loại port: nhập tay ở model switch (gộp hoa thường), model server chỉ chọn loại đã có.
func TestPortTypes(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError

	// Chưa model switch nào có loại → model server không chọn được loại "Quang".
	p0 := port0
	p0.PortType = strp("Quang")
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, model1(p0, port1, mgmt)); !errors.As(err, &rule) {
		t.Fatalf("loại chưa có ở model switch phải bị chặn, được %v", err)
	}

	// Khai báo loại ở model switch (cắt khoảng trắng).
	if _, err := domain.UpdateSwitchModel(ctx, d, who, 1, domain.SwitchModelUpdate{Name: "QFX-4", PortType: strp("  Quang "), Ports: 4, UHeight: 1}); err != nil {
		t.Fatal(err)
	}
	// Model mới gõ "quang" → dùng cách viết có sẵn "Quang".
	id, err := domain.CreateSwitchModel(ctx, d, who, domain.SwitchModelCreate{Name: "EX-48", PortType: strp("quang"), Ports: 48, MemberCount: 1, UHeight: 1})
	if err != nil {
		t.Fatal(err)
	}
	var got string
	d.R.QueryRow(`SELECT port_type FROM switch_models WHERE id = ?`, id).Scan(&got)
	if got != "Quang" {
		t.Fatalf("loại phải gộp về %q, được %q", "Quang", got)
	}
	types, err := domain.PortTypes(ctx, d.R)
	if err != nil || len(types) != 1 || types[0] != "Quang" {
		t.Fatalf("PortTypes = %v %v", types, err)
	}

	// Model server chọn "quang" → lưu "Quang", không gỡ dây, ghi mô tả.
	p0.PortType = strp("quang")
	req := model1(p0, port1, mgmt)
	req.Description = strp("  Server lưu trữ  ")
	imp, err := domain.UpdateServerModel(ctx, d, who, 1, req)
	if err != nil || !imp.Changed || imp.CablesRemoved != 0 {
		t.Fatalf("sửa loại port: %+v %v", imp, err)
	}
	models, err := domain.ListServerModels(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	m := models[0]
	if m.ID != 1 {
		for _, x := range models {
			if x.ID == 1 {
				m = x
			}
		}
	}
	if m.Description == nil || *m.Description != "Server lưu trữ" {
		t.Fatalf("mô tả = %v", m.Description)
	}
	for _, p := range m.Ports {
		if p.Name == "port0" && (p.PortType == nil || *p.PortType != "Quang") {
			t.Fatalf("port0 loại = %v", p.PortType)
		}
	}

	// Đổi loại của mọi model switch thành "Đồng": port0 giữ "Quang" cũ vẫn lưu được (không đổi),
	// nhưng port mới chọn "Quang" bị chặn.
	for _, sid := range []int64{1, id} {
		name := map[int64]string{1: "QFX-4", id: "EX-48"}[sid]
		ports := map[int64]int{1: 4, id: 48}[sid]
		if _, err := domain.UpdateSwitchModel(ctx, d, who, sid, domain.SwitchModelUpdate{Name: name, PortType: strp("Đồng"), Ports: ports, UHeight: 1}); err != nil {
			t.Fatal(err)
		}
	}
	req.Description = nil
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, req); err != nil {
		t.Fatalf("giữ nguyên loại cũ phải cho lưu: %v", err)
	}
	p1 := port1
	p1.PortType = strp("Quang")
	if _, err := domain.UpdateServerModel(ctx, d, who, 1, model1(p0, p1, mgmt)); !errors.As(err, &rule) {
		t.Fatalf("port khác chọn loại không còn tồn tại phải bị chặn, được %v", err)
	}
}

// Số hàng port: mặc định 2, chỉ 1..8.
func TestSwitchModelPortRows(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}
	var rule *domain.RuleError

	id, err := domain.CreateSwitchModel(ctx, d, who, domain.SwitchModelCreate{Name: "EX-24", Ports: 24, MemberCount: 1, UHeight: 1})
	if err != nil {
		t.Fatal(err)
	}
	rowsOf := func(id int64) int {
		var n int
		d.R.QueryRow(`SELECT port_rows FROM switch_models WHERE id = ?`, id).Scan(&n)
		return n
	}
	if n := rowsOf(id); n != 2 {
		t.Fatalf("mặc định 2 hàng, được %d", n)
	}
	if _, err := domain.UpdateSwitchModel(ctx, d, who, id, domain.SwitchModelUpdate{Name: "EX-24", PortRows: 9, Ports: 24, UHeight: 1}); !errors.As(err, &rule) {
		t.Fatalf("9 hàng phải bị chặn, được %v", err)
	}
	imp, err := domain.UpdateSwitchModel(ctx, d, who, id, domain.SwitchModelUpdate{Name: "EX-24", PortRows: 1, Ports: 24, UHeight: 1})
	if err != nil || !imp.Changed || rowsOf(id) != 1 {
		t.Fatalf("đổi 1 hàng: %+v %v %d", imp, err, rowsOf(id))
	}
	list, err := domain.ListSwitches(ctx, d.R)
	if err != nil || len(list) == 0 || list[0].PortRows != 2 {
		t.Fatalf("switch dữ liệu mẫu phải có portRows 2: %v", err)
	}
}
