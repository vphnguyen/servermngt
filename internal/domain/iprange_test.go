package domain

import (
	"net/netip"
	"testing"
)

func mustRange(t *testing.T, cidr, gw string) IPRange {
	t.Helper()
	r, err := ParseRange(cidr, gw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func addrs(ss ...string) map[netip.Addr]bool {
	m := map[netip.Addr]bool{}
	for _, s := range ss {
		m[netip.MustParseAddr(s)] = true
	}
	return m
}

func TestParseRange(t *testing.T) {
	r := mustRange(t, "10.0.0.5/24", "10.0.0.1")
	if r.Network().String() != "10.0.0.0" || r.Broadcast().String() != "10.0.0.255" {
		t.Fatalf("network/broadcast sai: %v %v", r.Network(), r.Broadcast())
	}
	for _, bad := range []string{"", "10.0.0.0", "2001:db8::/64", "abc/24"} {
		if _, err := ParseRange(bad, ""); err == nil {
			t.Errorf("ParseRange(%q) phải lỗi", bad)
		}
	}
	if _, err := ParseRange("10.0.0.0/24", "gw"); err == nil {
		t.Error("gateway sai phải lỗi")
	}
}

// Quy tắc 2: network, gateway, broadcast giữ chỗ.
func TestReservedAndCounts(t *testing.T) {
	r := mustRange(t, "10.0.0.0/29", "10.0.0.1")
	for s, want := range map[string]bool{
		"10.0.0.0": true, "10.0.0.1": true, "10.0.0.7": true,
		"10.0.0.2": false, "10.0.0.6": false,
	} {
		if got := r.Reserved(netip.MustParseAddr(s)); got != want {
			t.Errorf("Reserved(%s) = %v, muốn %v", s, got, want)
		}
	}
	if n := r.UsableCount(); n != 5 {
		t.Errorf("/29 có gateway: UsableCount = %d, muốn 5", n)
	}
	if n := mustRange(t, "10.0.0.0/29", "").UsableCount(); n != 6 {
		t.Errorf("/29 không gateway: UsableCount = %d, muốn 6", n)
	}
	if n := mustRange(t, "10.0.0.0/32", "").UsableCount(); n != 0 {
		t.Errorf("/32: UsableCount = %d, muốn 0", n)
	}
	used := addrs("10.0.0.2", "10.0.0.3", "10.0.1.9", "10.0.0.1")
	if n := r.FreeCount(used); n != 3 {
		t.Errorf("FreeCount = %d, muốn 3 (chỉ trừ IP đã dùng trong range, không trừ trùng gateway)", n)
	}
}

// Quy tắc 3: gợi ý IP trống đầu tiên; cấp N IP một lần.
func TestFreeAddrs(t *testing.T) {
	r := mustRange(t, "10.0.0.0/29", "10.0.0.1")
	got := r.FreeAddrs(addrs("10.0.0.3"), 3)
	want := []string{"10.0.0.2", "10.0.0.4", "10.0.0.5"}
	if len(got) != len(want) {
		t.Fatalf("FreeAddrs = %v, muốn %v", got, want)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Fatalf("FreeAddrs = %v, muốn %v", got, want)
		}
	}
	if got := r.FreeAddrs(nil, 100); len(got) != 5 {
		t.Fatalf("hết chỗ phải trả tối đa số trống (5), được %d", len(got))
	}
	all := addrs("10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5", "10.0.0.6")
	if got := r.FreeAddrs(all, 1); len(got) != 0 {
		t.Fatalf("range đầy phải trả rỗng, được %v", got)
	}
}

func TestFreeAddrsLastRange(t *testing.T) {
	// Không tràn số ở cuối không gian IPv4.
	r := mustRange(t, "255.255.255.248/29", "")
	got := r.FreeAddrs(nil, 10)
	if len(got) != 6 || got[5].String() != "255.255.255.254" {
		t.Fatalf("FreeAddrs cuối dải = %v", got)
	}
}
