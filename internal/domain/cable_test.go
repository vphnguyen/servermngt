package domain_test

import (
	"testing"

	"github.com/vphnguyen/servermngt/internal/domain"
)

// Định dạng dây (quyết định 2026-12-31): cùng Building + DC/Hall → "(B.Hall): …"; khác Hall → tọa độ đầy đủ.
func TestFormatCable(t *testing.T) {
	srv := domain.CableEnd{Building: "HCM02", Room: "L03_01", Rack: "F1", UStart: 3, UHeight: 4, Port: "port0", Device: "SN1"}
	sw := domain.CableEnd{Building: "HCM02", Room: "L03_01", Rack: "F1", UStart: 40, UHeight: 1, Port: "et-0/0/2", Device: "LEAF-01"}
	cases := []struct {
		name    string
		srv, sw domain.CableEnd
		want    string
	}{
		{"cùng hall", srv, sw, "(HCM02.L03_01): F1.U3_6.port0 <---> F1.U40.et-0/0/2"},
		{"khác hall", srv, func() domain.CableEnd { x := sw; x.Room, x.Rack = "L04_02", "F7"; return x }(), "L03_01.F1.U3_6.port0 <---> L04_02.F7.U40.et-0/0/2"},
		{"khác building", srv, func() domain.CableEnd { x := sw; x.Building = "HN01"; return x }(), "HCM02.L03_01.F1.U3_6.port0 <---> HN01.L03_01.F1.U40.et-0/0/2"},
		{"switch chưa có vị trí", srv, func() domain.CableEnd { x := sw; x.Rack, x.Room = "", ""; return x }(), "L03_01.F1.U3_6.port0 <---> LEAF-01.et-0/0/2"},
	}
	for _, c := range cases {
		if got := domain.FormatCable(c.srv, c.sw); got != c.want {
			t.Errorf("%s: %q, muốn %q", c.name, got, c.want)
		}
	}
}
