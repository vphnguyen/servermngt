package domain

import (
	"context"
	"database/sql"
	"net/netip"
	"sort"
)

// Querier là phần chung của *sql.DB và *sql.Tx dùng để đọc.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// PortConn là một port của server (theo model) và dây đang cắm (nếu có).
type PortConn struct {
	ModelPortID  int64   `json:"modelPortId"`
	Name         string  `json:"name"`     // port0, port1, ..., mgmt
	Kind         string  `json:"kind"`     // Data | Mgmt
	Speed        string  `json:"speed"`    // 25G, 1G...
	PortType     *string `json:"portType"` // quang, đồng... (theo model server)
	SwitchID     *int64  `json:"switchId"`
	Switch       string  `json:"switch"` // "" khi chưa cắm
	Cluster      string  `json:"cluster"`
	SwitchPortID *int64  `json:"switchPortId"`
	SwitchPort   string  `json:"switchPort"` // "et-0/0/12"
	// Vị trí member switch đang cắm (tọa độ đầy đủ / rút gọn).
	SwitchLocation      string `json:"switchLocation"`
	SwitchLocationShort string `json:"switchLocationShort"`
	SwitchBuildingName  string `json:"switchBuildingName"` // ghép vào tọa độ khi bật "Tọa độ kèm Building"
	// Dây lỗi (đánh dấu ở trang server): lúc nào, ai, ghi chú.
	Faulty    bool    `json:"faulty"`
	FaultAt   *string `json:"faultAt"`
	FaultBy   *string `json:"faultBy"`
	FaultNote *string `json:"faultNote"`
}

// ServerIP là một IP đã cấp cho server. Loại IP lấy theo loại range.
type ServerIP struct {
	ID      int64   `json:"id"`
	Address string  `json:"address"`
	Kind    string  `json:"kind"` // Data | Mgmt
	RangeID int64   `json:"rangeId"`
	CIDR    string  `json:"cidr"`
	VLAN    *string `json:"vlan"`
	Cluster string  `json:"cluster"`
	Warning *string `json:"warning"`
}

// ServerRow là một dòng trong danh sách server.
type ServerRow struct {
	ID             int64      `json:"id"`
	Serial         string     `json:"serial"`
	SerialIsTemp   bool       `json:"serialIsTemp"`
	Group          *string    `json:"group"`
	Function       *string    `json:"function"`
	Note           *string    `json:"note"`
	ModelID        int64      `json:"modelId"`
	Model          string     `json:"model"`
	UHeight        int        `json:"uHeight"`
	Room           string     `json:"room"`         // DC/Hall, "" khi đã thu hồi
	BuildingID     *int64     `json:"buildingId"`   // nil khi đã thu hồi
	Building       string     `json:"building"`     // "Tên (Mô tả)", "" khi đã thu hồi
	BuildingName   string     `json:"buildingName"` // chỉ tên, ghép vào tọa độ khi bật "Tọa độ kèm Building"
	Rack           string     `json:"rack"`         // "" khi đã thu hồi
	UStart         *int       `json:"uStart"`
	Location       string     `json:"location"`      // "L03_01.F12.U4_7", "" khi đã thu hồi
	LocationShort  string     `json:"locationShort"` // "L03_01.F12.U4(4)"
	Retired        bool       `json:"retired"`
	PortsTotal     int        `json:"portsTotal"`
	PortsConnected int        `json:"portsConnected"`
	IPCount        int        `json:"ipCount"`
	IPWarnings     int        `json:"ipWarnings"`
	PowerW         *float64   `json:"powerW"` // nil = model chưa có thông số
	CablesFaulty   int        `json:"cablesFaulty"`
	Ports          []PortConn `json:"ports"`
	IPs            []ServerIP `json:"ips"`
}

// HistoryRow là một dòng lịch sử thay đổi.
type HistoryRow struct {
	ID     int64   `json:"id"`
	At     string  `json:"at"` // UTC, 'YYYY-MM-DD HH:MM:SS'
	Actor  string  `json:"actor"`
	Action string  `json:"action"`
	Old    *string `json:"old"`
	New    *string `json:"new"`
}

// ServerDetail là màn hình chi tiết server.
type ServerDetail struct {
	ServerRow
	History []HistoryRow `json:"history"`
}

const serversSQL = `
SELECT s.id, s.serial, s.serial_is_temp, s.group_name, s.function_name, s.note, s.manual_status,
       s.model_id, t.name, t.u_height, t.psu_count, t.psu_watt, t.load_factor,
       rm.code, r.code, s.u_start, rm.building_id, ` + buildingLabelB + `, b.name
  FROM servers s
  JOIN server_models t ON t.id = s.model_id
  LEFT JOIN racks r ON r.id = s.rack_id
  LEFT JOIN rooms rm ON rm.id = r.room_id
  LEFT JOIN buildings b ON b.id = rm.building_id
 WHERE (?1 IS NULL OR s.id = ?1)
 ORDER BY s.id`

// ListServers trả về toàn bộ server (kể cả đã thu hồi), kèm port và IP.
func ListServers(ctx context.Context, q Querier) ([]ServerRow, error) {
	return loadServers(ctx, q, nil)
}

// GetServer trả về chi tiết một server, kèm lịch sử.
func GetServer(ctx context.Context, q Querier, id int64) (ServerDetail, error) {
	rows, err := loadServers(ctx, q, id)
	if err != nil {
		return ServerDetail{}, err
	}
	if len(rows) == 0 {
		return ServerDetail{}, ErrNotFound
	}
	hist, err := serverHistory(ctx, q, id)
	if err != nil {
		return ServerDetail{}, err
	}
	return ServerDetail{ServerRow: rows[0], History: hist}, nil
}

// loadServers: id = nil để lấy tất cả.
func loadServers(ctx context.Context, q Querier, id any) ([]ServerRow, error) {
	rows, err := q.QueryContext(ctx, serversSQL, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ServerRow{}
	for rows.Next() {
		var (
			s            ServerRow
			manual       sql.NullString
			psu          sql.NullInt64
			watt, factor sql.NullFloat64
			room, rack   sql.NullString
			uStart       sql.NullInt64
			buildingID   *int64
			building     sql.NullString
			buildingName sql.NullString
		)
		if err := rows.Scan(&s.ID, &s.Serial, &s.SerialIsTemp, &s.Group, &s.Function, &s.Note, &manual,
			&s.ModelID, &s.Model, &s.UHeight, &psu, &watt, &factor,
			&room, &rack, &uStart, &buildingID, &building, &buildingName); err != nil {
			return nil, err
		}

		s.Retired = !rack.Valid || manual.String == "Thu hồi"
		if !s.Retired {
			s.Rack = rack.String
			s.Room = room.String
			s.BuildingID = buildingID
			s.Building = building.String
			s.BuildingName = buildingName.String
			if uStart.Valid {
				u := int(uStart.Int64)
				s.UStart = &u
			}
			if room.Valid && uStart.Valid {
				s.Location = FormatLocation(room.String, rack.String, int(uStart.Int64), s.UHeight)
				s.LocationShort = FormatLocationShort(room.String, rack.String, int(uStart.Int64), s.UHeight)
			}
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
			s.PowerW = &w
		}
		s.Ports = []PortConn{}
		s.IPs = []ServerIP{}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	idx := make(map[int64]int, len(out))
	for i := range out {
		idx[out[i].ID] = i
	}
	if err := attachPorts(ctx, q, id, out, idx); err != nil {
		return nil, err
	}
	if err := attachIPs(ctx, q, id, out, idx); err != nil {
		return nil, err
	}
	return out, nil
}

const portsSQL = `
SELECT s.id, tp.id, tp.name, tp.kind, tp.speed, tp.port_type,
       sw.id, sw.name, cl.name, p.id, m.member_no, p.port_no, srm.code, srk.code, m.u_start, m.u_height, sbd.name,
       c.fault_at, c.fault_by, c.fault_note
  FROM servers s
  JOIN server_model_ports tp ON tp.model_id = s.model_id
  LEFT JOIN connections c ON c.server_id = s.id AND c.model_port_id = tp.id
  LEFT JOIN switch_ports p ON p.id = c.switch_port_id
  LEFT JOIN switch_members m ON m.id = p.member_id
  LEFT JOIN switches sw ON sw.id = m.switch_id
  LEFT JOIN switch_clusters cl ON cl.id = sw.cluster_id
  LEFT JOIN racks srk ON srk.id = m.rack_id
  LEFT JOIN rooms srm ON srm.id = srk.room_id
  LEFT JOIN buildings sbd ON sbd.id = srm.building_id
 WHERE (?1 IS NULL OR s.id = ?1)
 ORDER BY s.id, tp.kind = 'Mgmt', length(tp.name), tp.name`

func attachPorts(ctx context.Context, q Querier, id any, out []ServerRow, idx map[int64]int) error {
	rows, err := q.QueryContext(ctx, portsSQL, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			sid             int64
			p               PortConn
			swName, cluster sql.NullString
			member, portNo  sql.NullInt64
			swRoom, swRack  sql.NullString
			swBuilding      sql.NullString
			swU, swH        sql.NullInt64
		)
		if err := rows.Scan(&sid, &p.ModelPortID, &p.Name, &p.Kind, &p.Speed, &p.PortType,
			&p.SwitchID, &swName, &cluster, &p.SwitchPortID, &member, &portNo, &swRoom, &swRack, &swU, &swH, &swBuilding,
			&p.FaultAt, &p.FaultBy, &p.FaultNote); err != nil {
			return err
		}
		i, ok := idx[sid]
		if !ok {
			continue
		}
		if p.SwitchPortID != nil {
			p.Switch = swName.String
			p.Cluster = cluster.String
			p.SwitchPort = DisplayPort(int(member.Int64), int(portNo.Int64), p.Speed)
			if swRoom.Valid && swRack.Valid && swU.Valid {
				p.SwitchLocation = FormatLocation(swRoom.String, swRack.String, int(swU.Int64), int(swH.Int64))
				p.SwitchLocationShort = FormatLocationShort(swRoom.String, swRack.String, int(swU.Int64), int(swH.Int64))
				p.SwitchBuildingName = swBuilding.String
			}
			out[i].PortsConnected++
			if p.FaultAt != nil {
				p.Faulty = true
				out[i].CablesFaulty++
			}
		}
		out[i].PortsTotal++
		out[i].Ports = append(out[i].Ports, p)
	}
	return rows.Err()
}

const ipsSQL = `
SELECT i.server_id, i.id, i.address, r.kind, r.id, r.cidr, ` + vlanLabelSQL + `, coalesce(cl.name, ''), i.warning
  FROM ips i
  JOIN ip_ranges r ON r.id = i.range_id` + vlanJoinSQL + `
  LEFT JOIN switch_clusters cl ON cl.id = r.cluster_id
 WHERE i.server_id IS NOT NULL AND (?1 IS NULL OR i.server_id = ?1)`

func attachIPs(ctx context.Context, q Querier, id any, out []ServerRow, idx map[int64]int) error {
	rows, err := q.QueryContext(ctx, ipsSQL, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var ip ServerIP
		if err := rows.Scan(&sid, &ip.ID, &ip.Address, &ip.Kind, &ip.RangeID, &ip.CIDR, &ip.VLAN, &ip.Cluster, &ip.Warning); err != nil {
			return err
		}
		i, ok := idx[sid]
		if !ok {
			continue
		}
		out[i].IPCount++
		if ip.Warning != nil {
			out[i].IPWarnings++
		}
		out[i].IPs = append(out[i].IPs, ip)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range out {
		sortIPs(out[i].IPs)
	}
	return nil
}

// sortIPs: Mgmt sau Data, trong cùng loại xếp theo giá trị số của địa chỉ.
func sortIPs(ips []ServerIP) {
	sort.SliceStable(ips, func(a, b int) bool {
		if ips[a].Kind != ips[b].Kind {
			return ips[a].Kind == "Data"
		}
		x, errX := netip.ParseAddr(ips[a].Address)
		y, errY := netip.ParseAddr(ips[b].Address)
		if errX != nil || errY != nil {
			return ips[a].Address < ips[b].Address
		}
		return x.Less(y)
	})
}

func serverHistory(ctx context.Context, q Querier, id int64) ([]HistoryRow, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, at, actor, action, old_value, new_value
		   FROM history WHERE object_type = 'server' AND object_id = ?
		  ORDER BY id DESC LIMIT 500`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRow{}
	for rows.Next() {
		var h HistoryRow
		if err := rows.Scan(&h.ID, &h.At, &h.Actor, &h.Action, &h.Old, &h.New); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
