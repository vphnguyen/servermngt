package domain

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// IPRange là một range IPv4 cùng gateway (giữ chỗ). Thuần tính toán, không đụng DB.
type IPRange struct {
	Prefix  netip.Prefix
	Gateway netip.Addr // zero value nếu range không có gateway
}

// ParseRange đọc CIDR và gateway. Giai đoạn 1 chỉ hỗ trợ IPv4.
func ParseRange(cidr, gateway string) (IPRange, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil || !p.Addr().Is4() {
		return IPRange{}, fmt.Errorf("CIDR không hợp lệ (chỉ hỗ trợ IPv4): %q", cidr)
	}
	r := IPRange{Prefix: p.Masked()}
	if g := strings.TrimSpace(gateway); g != "" {
		a, err := netip.ParseAddr(g)
		if err != nil || !a.Is4() {
			return IPRange{}, fmt.Errorf("gateway không hợp lệ: %q", gateway)
		}
		r.Gateway = a
	}
	return r, nil
}

// ParseIPv4 chuẩn hóa một địa chỉ IPv4 nhập tay.
func ParseIPv4(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || !a.Is4() {
		return netip.Addr{}, false
	}
	return a, true
}

func toU32(a netip.Addr) uint32 {
	b := a.As4()
	return binary.BigEndian.Uint32(b[:])
}

func fromU32(u uint32) netip.Addr {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], u)
	return netip.AddrFrom4(b)
}

func (r IPRange) size() uint64 { return uint64(1) << (32 - r.Prefix.Bits()) }

// Network là địa chỉ đầu range.
func (r IPRange) Network() netip.Addr { return r.Prefix.Addr() }

// Broadcast là địa chỉ cuối range.
func (r IPRange) Broadcast() netip.Addr {
	return fromU32(uint32(uint64(toU32(r.Network())) + r.size() - 1))
}

// Contains cho biết a nằm trong range.
func (r IPRange) Contains(a netip.Addr) bool { return r.Prefix.Contains(a) }

// Reserved: network, gateway, broadcast được giữ chỗ, không cấp (quy tắc 2).
func (r IPRange) Reserved(a netip.Addr) bool {
	return a == r.Network() || a == r.Broadcast() || (r.Gateway.IsValid() && a == r.Gateway)
}

// UsableCount là số địa chỉ có thể cấp (chưa trừ địa chỉ đã dùng).
func (r IPRange) UsableCount() int {
	reserved := map[netip.Addr]bool{r.Network(): true, r.Broadcast(): true}
	if r.Gateway.IsValid() && r.Contains(r.Gateway) {
		reserved[r.Gateway] = true
	}
	n := int64(r.size()) - int64(len(reserved))
	if n < 0 {
		return 0
	}
	return int(n)
}

// FreeCount là số địa chỉ còn cấp được, với used là tập địa chỉ đã cấp (toàn hệ thống).
func (r IPRange) FreeCount(used map[netip.Addr]bool) int {
	n := r.UsableCount()
	for a := range used {
		if r.Contains(a) && !r.Reserved(a) {
			n--
		}
	}
	return max(n, 0)
}

// FreeAddrs trả về tối đa n địa chỉ trống đầu tiên theo thứ tự tăng dần (quy tắc 3).
func (r IPRange) FreeAddrs(used map[netip.Addr]bool, n int) []netip.Addr {
	var out []netip.Addr
	start, end := uint64(toU32(r.Network())), uint64(toU32(r.Broadcast()))
	for u := start; u <= end && len(out) < n; u++ {
		a := fromU32(uint32(u))
		if r.Reserved(a) || used[a] {
			continue
		}
		out = append(out, a)
	}
	return out
}

// vnZone: giờ Việt Nam (UTC+7) cho "hôm nay"; không phụ thuộc tzdata trong container.
var vnZone = time.FixedZone("ICT", 7*3600)

// Today là ngày hôm nay theo giờ VN, dạng YYYY-MM-DD.
func Today() string { return time.Now().In(vnZone).Format(time.DateOnly) }

// ParseDate nhận YYYY-MM-DD hoặc DD/MM/YYYY, trả về YYYY-MM-DD.
func ParseDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.DateOnly, "02/01/2006", "2/1/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format(time.DateOnly), true
		}
	}
	return "", false
}
