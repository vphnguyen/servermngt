package domain

import (
	"context"
	"database/sql"
	"math"
	"net/netip"
	"strconv"
)

// RackItem là một thiết bị chiếm U trong rack (server hoặc một member của switch).
type RackItem struct {
	Type    string   `json:"type"` // server | switch
	ID      int64    `json:"id"`   // id server hoặc id switch
	Label   string   `json:"label"`
	Model   string   `json:"model"`
	Group   *string  `json:"group,omitempty"`
	UStart  int      `json:"uStart"`
	UHeight int      `json:"uHeight"`
	PowerW  *float64 `json:"powerW"` // chỉ server; nil = model chưa có thông số

	Room          string `json:"room"`          // DC/Hall của rack, để dựng nhãn dây
	BuildingName  string `json:"buildingName"`  // building của rack
	Location      string `json:"location"`      // "L03_01.F12.U4_7"
	LocationShort string `json:"locationShort"` // "L03_01.F12.U4(4)"
	IP            string `json:"ip"`            // chỉ server: IP Data (gồm public) nhỏ nhất, "" nếu chưa có
	IPMgmt        string `json:"ipMgmt"`        // chỉ server: IP Mgmt nhỏ nhất

	Color    *string    `json:"color"`              // màu theo model; nil = mặc định
	MemberNo int        `json:"memberNo,omitempty"` // chỉ switch: số member
	Links    []RackLink `json:"links,omitempty"`    // chỉ server: dây gộp theo (member switch, loại port, màu port)
}

// RackLink là một nhóm dây của server tới một member switch, cùng loại port và cùng màu port — vẽ thành 1 dây.
type RackLink struct {
	SwitchID int64       `json:"switchId"`
	MemberNo int         `json:"memberNo"`
	Switch   string      `json:"switch"` // tên switch
	Kind     string      `json:"kind"`   // Data | Mgmt
	Color    *string     `json:"color"`  // màu port trong model server; nil = mặc định theo loại
	Ports    []string    `json:"ports"`  // "port0 → xe-1/0/3"
	Cables   []LinkCable `json:"cables"` // cùng thứ tự Ports; web dựng nhãn dây theo Settings
}

// LinkCable là một dây trong RackLink: port server và lỗ switch kèm tọa độ switch (member).
type LinkCable struct {
	Name                string `json:"name"`       // port server
	SwitchPort          string `json:"switchPort"` // "et-0/0/2"
	SwitchLocation      string `json:"switchLocation"`
	SwitchLocationShort string `json:"switchLocationShort"`
	SwitchBuildingName  string `json:"switchBuildingName"`
}

// RackView là một rack kèm vị trí, U đã dùng, công suất và các thiết bị.
type RackView struct {
	ID           int64      `json:"id"`
	Code         string     `json:"code"`
	RoomID       int64      `json:"roomId"`
	Room         string     `json:"room"`
	RoomKind     string     `json:"roomKind"` // DC | Hall
	BuildingID   int64      `json:"buildingId"`
	Building     string     `json:"building"`     // tên kèm mô tả
	BuildingName string     `json:"buildingName"` // tên building (không mô tả)
	SiteID       int64      `json:"siteId"`
	Site         string     `json:"site"`
	VoltageV     float64    `json:"voltageV"`
	UCount       int        `json:"uCount"`
	UUsed        int        `json:"uUsed"`
	PowerLimitW  float64    `json:"powerLimitW"`
	PowerW       float64    `json:"powerW"`
	CurrentA     float64    `json:"currentA"`
	MissingPower int        `json:"missingPower"` // số server có model chưa đủ thông số công suất
	Over         bool       `json:"over"`         // vượt ngưỡng công suất
	Items        []RackItem `json:"items"`
	NoUnit       int        `json:"noUnit"` // số thiết bị thuộc rack nhưng chưa có U
}

// CurrentA = W / điện áp site (quy tắc 11), làm tròn 0.1 A. Điện áp ≤ 0 → 0.
func CurrentA(w, voltage float64) float64 {
	if voltage <= 0 {
		return 0
	}
	return math.Round(w/voltage*10) / 10
}

// OverLimit: rack vượt ngưỡng khi công suất lớn hơn ngưỡng (bằng ngưỡng chưa tính là vượt).
func OverLimit(powerW, limitW float64) bool {
	return limitW > 0 && powerW > limitW
}

const racksSQL = `
SELECT r.id, r.code, r.u_count, r.power_limit_w,
       rm.id, rm.code, rm.kind, b.id, ` + buildingLabelB + `, b.name, st.id, st.name, st.voltage_v
  FROM racks r
  JOIN rooms rm ON rm.id = r.room_id
  JOIN buildings b ON b.id = rm.building_id
  JOIN sites st ON st.id = b.site_id
 ORDER BY r.id`

// Server thu hồi (không có rack hoặc trạng thái "Thu hồi") không chiếm U, không tính công suất (quy tắc 7).
const rackServersSQL = `
SELECT s.id, s.serial, s.group_name, t.name, t.color, s.rack_id, s.u_start, t.u_height,
       t.psu_count, t.psu_watt, t.load_factor
  FROM servers s
  JOIN server_models t ON t.id = s.model_id
 WHERE s.rack_id IS NOT NULL AND coalesce(s.manual_status, '') <> 'Thu hồi'
 ORDER BY s.id`

const rackSwitchesSQL = `
SELECT sw.id, sw.name, sm.name, sm.color, m.member_no, m.rack_id, m.u_start, m.u_height,
       (SELECT count(*) FROM switch_members x WHERE x.switch_id = sw.id)
  FROM switch_members m
  JOIN switches sw ON sw.id = m.switch_id
  JOIN switch_models sm ON sm.id = sw.model_id
 ORDER BY sw.id, m.member_no`

// ListRacks trả về mọi rack kèm thiết bị, U đã dùng và công suất.
func ListRacks(ctx context.Context, q Querier) ([]RackView, error) {
	out := []RackView{}
	idx := map[int64]int{}

	rows, err := q.QueryContext(ctx, racksSQL)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r RackView
		if err := rows.Scan(&r.ID, &r.Code, &r.UCount, &r.PowerLimitW,
			&r.RoomID, &r.Room, &r.RoomKind, &r.BuildingID, &r.Building, &r.BuildingName, &r.SiteID, &r.Site, &r.VoltageV); err != nil {
			rows.Close()
			return nil, err
		}
		r.Items = []RackItem{}
		idx[r.ID] = len(out)
		out = append(out, r)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, rackServersSQL)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var (
			it           = RackItem{Type: "server"}
			rackID       int64
			uStart       sql.NullInt64
			psu          sql.NullInt64
			watt, factor sql.NullFloat64
		)
		if err := rows.Scan(&it.ID, &it.Label, &it.Group, &it.Model, &it.Color, &rackID, &uStart, &it.UHeight,
			&psu, &watt, &factor); err != nil {
			rows.Close()
			return nil, err
		}
		i, ok := idx[rackID]
		if !ok {
			continue
		}
		spec := PowerSpec{}
		if psu.Valid {
			n := int(psu.Int64)
			spec.PSUCount = &n
		}
		if watt.Valid {
			spec.PSUWatt = &watt.Float64
		}
		if factor.Valid {
			spec.LoadFactor = &factor.Float64
		}
		if w, ok := spec.ServerPowerW(); ok {
			it.PowerW = &w
			out[i].PowerW += w
		} else {
			out[i].MissingPower++
		}
		addItem(&out[i], it, uStart)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, rackSwitchesSQL)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var (
			it              = RackItem{Type: "switch"}
			member, members int
			rackID          int64
			uStart          sql.NullInt64
		)
		if err := rows.Scan(&it.ID, &it.Label, &it.Model, &it.Color, &member, &rackID, &uStart, &it.UHeight, &members); err != nil {
			rows.Close()
			return nil, err
		}
		it.MemberNo = member
		if members > 1 {
			it.Label = it.Label + " #" + strconv.Itoa(member)
		}
		if i, ok := idx[rackID]; ok {
			addItem(&out[i], it, uStart)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	if err := attachFirstIPs(ctx, q, out); err != nil {
		return nil, err
	}
	if err := attachLinks(ctx, q, out); err != nil {
		return nil, err
	}

	for i := range out {
		r := &out[i]
		r.PowerW = math.Round(r.PowerW*10) / 10
		r.CurrentA = CurrentA(r.PowerW, r.VoltageV)
		r.Over = OverLimit(r.PowerW, r.PowerLimitW)
		r.UUsed = UnitsUsed(r.UCount, r.Items)
	}
	return out, nil
}

func addItem(r *RackView, it RackItem, uStart sql.NullInt64) {
	if !uStart.Valid || uStart.Int64 <= 0 {
		r.NoUnit++
		return
	}
	it.UStart = int(uStart.Int64)
	if it.UHeight < 1 {
		it.UHeight = 1
	}
	it.Room = r.Room
	it.BuildingName = r.BuildingName
	it.Location = FormatLocation(r.Room, r.Code, it.UStart, it.UHeight)
	it.LocationShort = FormatLocationShort(r.Room, r.Code, it.UStart, it.UHeight)
	r.Items = append(r.Items, it)
}

// attachFirstIPs gắn IP Data và IP Mgmt nhỏ nhất (theo giá trị số) cho từng server trong rack.
func attachFirstIPs(ctx context.Context, q Querier, racks []RackView) error {
	byServer := map[int64][]*RackItem{}
	for i := range racks {
		for j := range racks[i].Items {
			it := &racks[i].Items[j]
			if it.Type == "server" {
				byServer[it.ID] = append(byServer[it.ID], it)
			}
		}
	}
	if len(byServer) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx,
		`SELECT i.server_id, i.address, r.kind FROM ips i JOIN ip_ranges r ON r.id = i.range_id WHERE i.server_id IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var addr, kind string
		if err := rows.Scan(&sid, &addr, &kind); err != nil {
			return err
		}
		for _, it := range byServer[sid] {
			dst := &it.IP
			if kind == "Mgmt" {
				dst = &it.IPMgmt
			}
			if *dst == "" || addrLess(addr, *dst) {
				*dst = addr
			}
		}
	}
	return rows.Err()
}

// attachLinks gắn dây của từng server, gộp theo (member switch, loại port, màu port): mỗi nhóm vẽ 1 dây ở Rack view.
func attachLinks(ctx context.Context, q Querier, racks []RackView) error {
	byServer := map[int64][]*RackItem{}
	for i := range racks {
		for j := range racks[i].Items {
			it := &racks[i].Items[j]
			if it.Type == "server" {
				byServer[it.ID] = append(byServer[it.ID], it)
			}
		}
	}
	if len(byServer) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `
SELECT c.server_id, sw.id, sw.name, m.member_no, sp.port_no, p.name, p.kind, p.speed, p.color,
       coalesce(wb.name, ''), coalesce(wrm.code, ''), coalesce(wrk.code, ''), coalesce(m.u_start, 0), coalesce(m.u_height, 1)
  FROM connections c
  JOIN server_model_ports p ON p.id = c.model_port_id
  JOIN switch_ports sp ON sp.id = c.switch_port_id
  JOIN switch_members m ON m.id = sp.member_id
  JOIN switches sw ON sw.id = m.switch_id
  LEFT JOIN racks wrk ON wrk.id = m.rack_id
  LEFT JOIN rooms wrm ON wrm.id = wrk.room_id
  LEFT JOIN buildings wb ON wb.id = wrm.building_id
 ORDER BY c.server_id, sw.id, m.member_no, p.kind = 'Mgmt', length(p.name), p.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type key struct {
		sid, swID   int64
		member      int
		kind, color string
	}
	idx := map[key]int{}
	links := map[int64][]RackLink{}
	for rows.Next() {
		var (
			sid, swID      int64
			swName, pName  string
			kind, speed    string
			member, portNo int
			color          *string
			wb, wroom, wrk string
			wu, wh         int
		)
		if err := rows.Scan(&sid, &swID, &swName, &member, &portNo, &pName, &kind, &speed, &color,
			&wb, &wroom, &wrk, &wu, &wh); err != nil {
			return err
		}
		if _, ok := byServer[sid]; !ok {
			continue
		}
		k := key{sid, swID, member, kind, ""}
		if color != nil {
			k.color = *color
		}
		swPort := SpeedPrefix(speed) + SwitchPortName(member, portNo)
		port := pName + " → " + swPort
		lc := LinkCable{Name: pName, SwitchPort: swPort}
		if wrk != "" && wroom != "" {
			lc.SwitchLocation = FormatLocation(wroom, wrk, wu, wh)
			lc.SwitchLocationShort = FormatLocationShort(wroom, wrk, wu, wh)
			lc.SwitchBuildingName = wb
		}
		if i, ok := idx[k]; ok {
			links[sid][i].Ports = append(links[sid][i].Ports, port)
			links[sid][i].Cables = append(links[sid][i].Cables, lc)
			continue
		}
		idx[k] = len(links[sid])
		links[sid] = append(links[sid], RackLink{
			SwitchID: swID, MemberNo: member, Switch: swName, Kind: kind, Color: color, Ports: []string{port}, Cables: []LinkCable{lc},
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for sid, items := range byServer {
		for _, it := range items {
			it.Links = links[sid]
		}
	}
	return nil
}

func addrLess(a, b string) bool {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	if errX != nil || errY != nil {
		return a < b
	}
	return x.Less(y)
}

// UnitsUsed đếm số U (trong khoảng 1..uCount) có thiết bị; U bị chồng chỉ đếm một lần.
func UnitsUsed(uCount int, items []RackItem) int {
	used := map[int]bool{}
	for _, it := range items {
		for u := it.UStart; u < it.UStart+it.UHeight; u++ {
			if u >= 1 && u <= uCount {
				used[u] = true
			}
		}
	}
	return len(used)
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return err
}
