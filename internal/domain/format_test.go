package domain

import "testing"

func TestFormatLocation(t *testing.T) {
	cases := []struct {
		room, rack string
		start, h   int
		want       string
	}{
		{"L03_01", "F12", 4, 4, "L03_01.F12.U4_7"},
		{"L03_01", "F1", 3, 1, "L03_01.F1.U3"},
		{"L03_01", "F1", 40, 2, "L03_01.F1.U40_41"},
		{"L03_01", "F1", 5, 0, "L03_01.F1.U5"},
	}
	for _, c := range cases {
		if got := FormatLocation(c.room, c.rack, c.start, c.h); got != c.want {
			t.Errorf("FormatLocation(%v) = %q, muốn %q", c, got, c.want)
		}
	}
}

func TestDisplayPort(t *testing.T) {
	cases := []struct {
		member, port int
		speed, want  string
	}{
		{0, 12, "25G", "et-0/0/12"},
		{1, 3, "100G", "et-1/0/3"},
		{0, 5, "10G", "xe-0/0/5"},
		{0, 1, "1G", "ge-0/0/1"},
		{0, 7, "", "0/0/7"},
		{0, 7, "lạ", "0/0/7"},
		{0, 2, " 25g ", "et-0/0/2"},
	}
	for _, c := range cases {
		if got := DisplayPort(c.member, c.port, c.speed); got != c.want {
			t.Errorf("DisplayPort(%d,%d,%q) = %q, muốn %q", c.member, c.port, c.speed, got, c.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestServerPowerW(t *testing.T) {
	w, ok := PowerSpec{ptr(2), ptr(1600.0), ptr(0.35)}.ServerPowerW()
	if !ok || w != 1120 {
		t.Fatalf("2×1600×0.35 = %v (ok=%v), muốn 1120", w, ok)
	}
	if _, ok := (PowerSpec{ptr(2), nil, ptr(0.35)}).ServerPowerW(); ok {
		t.Fatal("thiếu W/PSU phải trả ok=false")
	}
	if _, ok := (PowerSpec{}).ServerPowerW(); ok {
		t.Fatal("model rỗng phải trả ok=false")
	}
}

func TestFormatLocationShort(t *testing.T) {
	cases := []struct {
		start, h int
		want     string
	}{
		{4, 4, "L03_01.F12.U4(4)"},
		{3, 1, "L03_01.F12.U3"},
		{10, 2, "L03_01.F12.U10(2)"},
	}
	for _, c := range cases {
		if got := FormatLocationShort("L03_01", "F12", c.start, c.h); got != c.want {
			t.Errorf("FormatLocationShort(%d, %d) = %q, muốn %q", c.start, c.h, got, c.want)
		}
	}
}
