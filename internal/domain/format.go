// Package domain chứa QUY TẮC NGHIỆP VỤ: thuần Go, không phụ thuộc HTTP, có unit test.
package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// FormatUnits hiển thị dải U: "U4" (1U) hoặc "U4_7" (từ U4 đến U7).
func FormatUnits(uStart, uHeight int) string {
	if uHeight <= 1 {
		return fmt.Sprintf("U%d", uStart)
	}
	return fmt.Sprintf("U%d_%d", uStart, uStart+uHeight-1)
}

// FormatLocation hiển thị vị trí dạng "L03_01.F12.U4_7". Dữ liệu vẫn lưu tách trường.
func FormatLocation(room, rack string, uStart, uHeight int) string {
	return room + "." + rack + "." + FormatUnits(uStart, uHeight)
}

// SwitchPortName là tên lỗ cắm "{member}/0/{n}", chưa có tiền tố tốc độ.
func SwitchPortName(member, port int) string {
	return fmt.Sprintf("%d/0/%d", member, port)
}

// SpeedPrefix trả về tiền tố theo tốc độ port server đang cắm:
// 1G → "ge-", 10G → "xe-", từ 25G trở lên → "et-". Không rõ tốc độ → "".
func SpeedPrefix(speed string) string {
	s := strings.ToUpper(strings.TrimSpace(speed))
	g, err := strconv.ParseFloat(strings.TrimSuffix(s, "G"), 64)
	if err != nil || !strings.HasSuffix(s, "G") {
		return ""
	}
	switch {
	case g >= 25:
		return "et-"
	case g >= 10:
		return "xe-"
	case g >= 1:
		return "ge-"
	}
	return ""
}

// DisplayPort hiển thị lỗ cắm kèm tiền tố, ví dụ "et-0/0/12". speed rỗng khi lỗ trống.
func DisplayPort(member, port int, speed string) string {
	return SpeedPrefix(speed) + SwitchPortName(member, port)
}

// PowerSpec là thông số nguồn của model server. nil = chưa có thông số.
type PowerSpec struct {
	PSUCount   *int
	PSUWatt    *float64
	LoadFactor *float64 // 0.35 = 35%
}

// ServerPowerW = số PSU × W/PSU × hệ số tải (quy tắc 11), làm tròn 0.1 W.
// ok = false khi model chưa đủ thông số.
func (p PowerSpec) ServerPowerW() (w float64, ok bool) {
	if p.PSUCount == nil || p.PSUWatt == nil || p.LoadFactor == nil {
		return 0, false
	}
	if *p.PSUCount < 0 || *p.PSUWatt < 0 || *p.LoadFactor < 0 {
		return 0, false
	}
	w = float64(*p.PSUCount) * *p.PSUWatt * *p.LoadFactor
	return math.Round(w*10) / 10, true
}

// FormatUnitsShort hiển thị U kiểu rút gọn: "U4(4)" = bắt đầu U4, cao 4U; 1U vẫn là "U3".
func FormatUnitsShort(uStart, uHeight int) string {
	if uHeight <= 1 {
		return fmt.Sprintf("U%d", uStart)
	}
	return fmt.Sprintf("U%d(%d)", uStart, uHeight)
}

// FormatLocationShort hiển thị vị trí kiểu rút gọn: "L03_01.F12.U4(4)".
func FormatLocationShort(room, rack string, uStart, uHeight int) string {
	return room + "." + rack + "." + FormatUnitsShort(uStart, uHeight)
}
