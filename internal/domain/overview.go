package domain

import (
	"context"
	"sort"
)

// NearLimitRatio: rack dùng từ 90% ngưỡng công suất trở lên là "sắp vượt".
const NearLimitRatio = 0.9

// Overview là màn Tổng quan.
type Overview struct {
	Servers ServerStats    `json:"servers"`
	Racks   RackStats      `json:"racks"`
	Ranges  RangeStats     `json:"ranges"`
	Watch   []RackPower    `json:"watch"`  // rack đã vượt hoặc sắp vượt ngưỡng, nặng nhất trước
	Recent  []HistoryEntry `json:"recent"` // thao tác gần nhất
	Issues  int            `json:"issues"` // mục "cần chuẩn hóa" chưa xử lý
}

// ServerStats: số server theo trạng thái. Một server có thể thuộc nhiều nhóm cảnh báo.
type ServerStats struct {
	Total        int `json:"total"`        // kể cả thu hồi
	Installed    int `json:"installed"`    // đang lắp đặt (có vị trí, không thu hồi)
	Retired      int `json:"retired"`      // thu hồi
	IPWarning    int `json:"ipWarning"`    // đang lắp đặt, có IP bị gắn cờ cảnh báo
	NotCabled    int `json:"notCabled"`    // đang lắp đặt, chưa cắm đủ dây theo model
	NoIP         int `json:"noIp"`         // đang lắp đặt, chưa có IP nào
	TempSerial   int `json:"tempSerial"`   // đang lắp đặt, serial tạm (TMP-...)
	MissingPower int `json:"missingPower"` // đang lắp đặt, model chưa có thông số công suất
}

// RackStats: tổng quan rack và công suất.
type RackStats struct {
	Total  int     `json:"total"`
	Over   int     `json:"over"`
	Near   int     `json:"near"`
	PowerW float64 `json:"powerW"`
	UUsed  int     `json:"uUsed"`
	UCount int     `json:"uCount"`
}

// RangeStats: tổng số IP cấp được / đã cấp trên các range đang cấp IP.
type RangeStats struct {
	Total      int `json:"total"`
	Assignable int `json:"assignable"`
	Usable     int `json:"usable"`
	Used       int `json:"used"`
	Warnings   int `json:"warnings"`
}

// RackPower là một rack trong danh sách cần chú ý.
type RackPower struct {
	ID          int64   `json:"id"`
	Label       string  `json:"label"` // "L03_01.F12"
	Site        string  `json:"site"`
	PowerW      float64 `json:"powerW"`
	PowerLimitW float64 `json:"powerLimitW"`
	CurrentA    float64 `json:"currentA"`
	Ratio       float64 `json:"ratio"` // PowerW / PowerLimitW
	Over        bool    `json:"over"`
}

// GetOverview tổng hợp số liệu cho màn Tổng quan.
func GetOverview(ctx context.Context, q Querier) (Overview, error) {
	var ov Overview
	servers, err := ListServers(ctx, q)
	if err != nil {
		return ov, err
	}
	for _, s := range servers {
		ov.Servers.Total++
		if s.Retired {
			ov.Servers.Retired++
			continue
		}
		ov.Servers.Installed++
		if s.IPWarnings > 0 {
			ov.Servers.IPWarning++
		}
		if s.PortsConnected < s.PortsTotal {
			ov.Servers.NotCabled++
		}
		if s.IPCount == 0 {
			ov.Servers.NoIP++
		}
		if s.SerialIsTemp {
			ov.Servers.TempSerial++
		}
		if s.PowerW == nil {
			ov.Servers.MissingPower++
		}
	}

	racks, err := ListRacks(ctx, q)
	if err != nil {
		return ov, err
	}
	ov.Watch = []RackPower{}
	for _, r := range racks {
		ov.Racks.Total++
		ov.Racks.PowerW += r.PowerW
		ov.Racks.UUsed += r.UUsed
		ov.Racks.UCount += r.UCount
		if r.PowerLimitW <= 0 {
			continue
		}
		ratio := r.PowerW / r.PowerLimitW
		if !r.Over && ratio < NearLimitRatio {
			continue
		}
		if r.Over {
			ov.Racks.Over++
		} else {
			ov.Racks.Near++
		}
		ov.Watch = append(ov.Watch, RackPower{
			ID: r.ID, Label: r.Room + "." + r.Code, Site: r.Site,
			PowerW: r.PowerW, PowerLimitW: r.PowerLimitW, CurrentA: r.CurrentA, Ratio: ratio, Over: r.Over,
		})
	}
	sort.SliceStable(ov.Watch, func(a, b int) bool { return ov.Watch[a].Ratio > ov.Watch[b].Ratio })

	ranges, err := ListRanges(ctx, q)
	if err != nil {
		return ov, err
	}
	for _, r := range ranges {
		ov.Ranges.Total++
		ov.Ranges.Warnings += r.Warnings
		if r.Assignable {
			ov.Ranges.Assignable++
			ov.Ranges.Usable += r.Usable
			ov.Ranges.Used += r.Used
		}
	}

	hist, err := ListHistory(ctx, q, HistoryFilter{Limit: 10})
	if err != nil {
		return ov, err
	}
	ov.Recent = hist.Items
	if ov.Issues, err = CountOpenIssues(ctx, q); err != nil {
		return ov, err
	}
	return ov, nil
}
