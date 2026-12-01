package domain

import (
	"context"
	"database/sql"
)

// Querier là phần chung của *sql.DB và *sql.Tx dùng để đọc.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// ServerRow là một dòng trong danh sách server.
type ServerRow struct {
	ID             int64    `json:"id"`
	Serial         string   `json:"serial"`
	SerialIsTemp   bool     `json:"serialIsTemp"`
	Name           *string  `json:"name"`
	Group          *string  `json:"group"`
	Note           *string  `json:"note"`
	Template       string   `json:"template"`
	UHeight        int      `json:"uHeight"`
	Rack           string   `json:"rack"`     // "" khi đã thu hồi
	Location       string   `json:"location"` // "L03_01.F12.U4_7", "" khi đã thu hồi
	Retired        bool     `json:"retired"`
	PortsTotal     int      `json:"portsTotal"`
	PortsConnected int      `json:"portsConnected"`
	IPCount        int      `json:"ipCount"`
	IPWarnings     int      `json:"ipWarnings"`
	PowerW         *float64 `json:"powerW"` // nil = template chưa có thông số
}

const serversSQL = `
SELECT s.id, s.serial, s.serial_is_temp, s.name, s.group_name, s.note, s.manual_status,
       t.name, t.u_height, t.psu_count, t.psu_watt, t.load_factor,
       rm.code, r.code, s.u_start,
       (SELECT count(*) FROM server_template_ports p WHERE p.template_id = t.id),
       (SELECT count(*) FROM connections c WHERE c.server_id = s.id),
       (SELECT count(*) FROM ips i WHERE i.server_id = s.id),
       (SELECT count(*) FROM ips i WHERE i.server_id = s.id AND i.warning IS NOT NULL)
  FROM servers s
  JOIN server_templates t ON t.id = s.template_id
  LEFT JOIN racks r ON r.id = s.rack_id
  LEFT JOIN rooms rm ON rm.id = r.room_id
 ORDER BY s.id`

// ListServers trả về toàn bộ server (kể cả đã thu hồi).
func ListServers(ctx context.Context, q Querier) ([]ServerRow, error) {
	rows, err := q.QueryContext(ctx, serversSQL)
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
		)
		if err := rows.Scan(&s.ID, &s.Serial, &s.SerialIsTemp, &s.Name, &s.Group, &s.Note, &manual,
			&s.Template, &s.UHeight, &psu, &watt, &factor,
			&room, &rack, &uStart,
			&s.PortsTotal, &s.PortsConnected, &s.IPCount, &s.IPWarnings); err != nil {
			return nil, err
		}

		s.Retired = !rack.Valid || manual.String == "Thu hồi"
		if !s.Retired {
			s.Rack = rack.String
			if room.Valid && uStart.Valid {
				s.Location = FormatLocation(room.String, rack.String, int(uStart.Int64), s.UHeight)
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
		out = append(out, s)
	}
	return out, rows.Err()
}

// SwitchRow là một dòng trong danh sách switch.
type SwitchRow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	NameIsTemp  bool    `json:"nameIsTemp"`
	Kind        string  `json:"kind"`
	Cluster     *string `json:"cluster"`
	Template    string  `json:"template"`
	Location    string  `json:"location"` // vị trí member đầu tiên
	MemberCount int     `json:"memberCount"`
	PortsTotal  int     `json:"portsTotal"`
	PortsUsed   int     `json:"portsUsed"`
	PortsUnused int     `json:"portsUnusable"` // lỗ đặt "không dùng"
}

const switchesSQL = `
SELECT sw.id, sw.name, sw.name_is_temp, sw.kind, c.name, st.name,
       rm.code, r.code, m.u_start, m.u_height,
       (SELECT count(*) FROM switch_members mm WHERE mm.switch_id = sw.id),
       (SELECT count(*) FROM switch_ports p JOIN switch_members mm ON mm.id = p.member_id
         WHERE mm.switch_id = sw.id),
       (SELECT count(*) FROM connections cn
          JOIN switch_ports p ON p.id = cn.switch_port_id
          JOIN switch_members mm ON mm.id = p.member_id
         WHERE mm.switch_id = sw.id),
       (SELECT count(*) FROM switch_ports p JOIN switch_members mm ON mm.id = p.member_id
         WHERE mm.switch_id = sw.id AND p.unusable = 1)
  FROM switches sw
  JOIN switch_templates st ON st.id = sw.template_id
  LEFT JOIN switch_clusters c ON c.id = sw.cluster_id
  LEFT JOIN switch_members m ON m.switch_id = sw.id
       AND m.member_no = (SELECT min(member_no) FROM switch_members WHERE switch_id = sw.id)
  LEFT JOIN racks r ON r.id = m.rack_id
  LEFT JOIN rooms rm ON rm.id = r.room_id
 ORDER BY sw.id`

// ListSwitches trả về toàn bộ switch kèm số lỗ đã cắm.
func ListSwitches(ctx context.Context, q Querier) ([]SwitchRow, error) {
	rows, err := q.QueryContext(ctx, switchesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SwitchRow{}
	for rows.Next() {
		var (
			s          SwitchRow
			room, rack sql.NullString
			uStart, uH sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.NameIsTemp, &s.Kind, &s.Cluster, &s.Template,
			&room, &rack, &uStart, &uH,
			&s.MemberCount, &s.PortsTotal, &s.PortsUsed, &s.PortsUnused); err != nil {
			return nil, err
		}
		if room.Valid && rack.Valid && uStart.Valid {
			s.Location = FormatLocation(room.String, rack.String, int(uStart.Int64), int(uH.Int64))
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
