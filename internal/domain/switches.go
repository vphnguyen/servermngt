package domain

import (
	"context"
	"database/sql"
)

// SwitchRow là một dòng trong danh sách switch.
type SwitchRow struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	NameIsTemp    bool    `json:"nameIsTemp"`
	Cluster       *string `json:"cluster"`
	Model         string  `json:"model"`
	PortType      *string `json:"portType"`      // loại port của model switch (quang, đồng...)
	PortRows      int     `json:"portRows"`      // số hàng port khi vẽ mặt switch
	BuildingID    *int64  `json:"buildingId"`    // tòa nhà của member đầu tiên
	BuildingName  string  `json:"buildingName"`  // tên building (không mô tả)
	Location      string  `json:"location"`      // vị trí member đầu tiên
	Room          string  `json:"room"`          // DC/Hall của member đầu tiên, "" khi chưa có vị trí
	LocationShort string  `json:"locationShort"` // kiểu rút gọn "L03_01.F12.U40"
	MemberCount   int     `json:"memberCount"`
	PortsTotal    int     `json:"portsTotal"`
	PortsUsed     int     `json:"portsUsed"`
	PortsUnused   int     `json:"portsUnusable"` // port đặt "không dùng"
}

const switchesSQL = `
SELECT sw.id, sw.name, sw.name_is_temp, c.name, st.name, st.port_type, st.port_rows, rm.building_id, bd.name,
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
  JOIN switch_models st ON st.id = sw.model_id
  LEFT JOIN switch_clusters c ON c.id = sw.cluster_id
  LEFT JOIN switch_members m ON m.switch_id = sw.id
       AND m.member_no = (SELECT min(member_no) FROM switch_members WHERE switch_id = sw.id)
  LEFT JOIN racks r ON r.id = m.rack_id
  LEFT JOIN rooms rm ON rm.id = r.room_id
  LEFT JOIN buildings bd ON bd.id = rm.building_id
 ORDER BY sw.id`

// ListSwitches trả về toàn bộ switch kèm số port đã cắm.
func ListSwitches(ctx context.Context, q Querier) ([]SwitchRow, error) {
	rows, err := q.QueryContext(ctx, switchesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SwitchRow{}
	for rows.Next() {
		var (
			s            SwitchRow
			room, rack   sql.NullString
			buildingName sql.NullString
			uStart, uH   sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.NameIsTemp, &s.Cluster, &s.Model, &s.PortType, &s.PortRows, &s.BuildingID, &buildingName,
			&room, &rack, &uStart, &uH,
			&s.MemberCount, &s.PortsTotal, &s.PortsUsed, &s.PortsUnused); err != nil {
			return nil, err
		}
		s.Room = room.String
		s.BuildingName = buildingName.String
		if room.Valid && rack.Valid && uStart.Valid {
			s.Location = FormatLocation(room.String, rack.String, int(uStart.Int64), int(uH.Int64))
			s.LocationShort = FormatLocationShort(room.String, rack.String, int(uStart.Int64), int(uH.Int64))
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SwitchPort là một port (lỗ cắm) của switch và server đang cắm vào (nếu có).
type SwitchPort struct {
	ID             int64   `json:"id"`
	Member         int     `json:"member"`
	PortNo         int     `json:"portNo"`
	Name           string  `json:"name"` // "et-0/0/12"; chưa cắm thì không có tiền tố
	Unusable       bool    `json:"unusable"`
	UnusableReason *string `json:"unusableReason"`
	ServerID       *int64  `json:"serverId"`
	Server         string  `json:"server"`     // serial (kèm tên nếu có)
	ServerPort     string  `json:"serverPort"` // port0, mgmt...

	// Tọa độ hai đầu dây (khi đã cắm), để web dựng nhãn dây theo Settings.
	ServerRoom          string `json:"serverRoom,omitempty"`
	ServerBuildingName  string `json:"serverBuildingName,omitempty"`
	ServerLocation      string `json:"serverLocation,omitempty"`
	ServerLocationShort string `json:"serverLocationShort,omitempty"`
	SwitchLocation      string `json:"switchLocation,omitempty"`
	SwitchLocationShort string `json:"switchLocationShort,omitempty"`
	SwitchBuildingName  string `json:"switchBuildingName,omitempty"`
}

// ListSwitchPorts trả về mọi port của switch theo thứ tự member, số port.
func ListSwitchPorts(ctx context.Context, q Querier, switchID int64) ([]SwitchPort, error) {
	if n, err := queryInt(ctx, q, `SELECT count(*) FROM switches WHERE id = ?`, switchID); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrNotFound
	}
	rows, err := q.QueryContext(ctx, `
SELECT p.id, m.member_no, p.port_no, p.unusable, p.unusable_reason,
       s.id, s.serial, tp.name, tp.speed,
       coalesce(sb.name, ''), coalesce(srm.code, ''), coalesce(srk.code, ''), coalesce(s.u_start, 0), coalesce(smo.u_height, 1),
       coalesce(wb.name, ''), coalesce(wrm.code, ''), coalesce(wrk.code, ''), coalesce(m.u_start, 0), coalesce(m.u_height, 1)
  FROM switch_ports p
  JOIN switch_members m ON m.id = p.member_id
  LEFT JOIN connections c ON c.switch_port_id = p.id
  LEFT JOIN servers s ON s.id = c.server_id
  LEFT JOIN server_models smo ON smo.id = s.model_id
  LEFT JOIN server_model_ports tp ON tp.id = c.model_port_id
  LEFT JOIN racks srk ON srk.id = s.rack_id
  LEFT JOIN rooms srm ON srm.id = srk.room_id
  LEFT JOIN buildings sb ON sb.id = srm.building_id
  LEFT JOIN racks wrk ON wrk.id = m.rack_id
  LEFT JOIN rooms wrm ON wrm.id = wrk.room_id
  LEFT JOIN buildings wb ON wb.id = wrm.building_id
 WHERE m.switch_id = ?
 ORDER BY m.member_no, p.port_no`, switchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SwitchPort{}
	for rows.Next() {
		var (
			p                SwitchPort
			serial, tpn, spd sql.NullString
			sb, sroom, srk   string
			wb, wroom, wrk   string
			su, sh, wu, wh   int
		)
		if err := rows.Scan(&p.ID, &p.Member, &p.PortNo, &p.Unusable, &p.UnusableReason,
			&p.ServerID, &serial, &tpn, &spd,
			&sb, &sroom, &srk, &su, &sh, &wb, &wroom, &wrk, &wu, &wh); err != nil {
			return nil, err
		}
		p.Name = DisplayPort(p.Member, p.PortNo, spd.String)
		if p.ServerID != nil {
			p.Server = serial.String
			p.ServerPort = tpn.String
			if srk != "" && sroom != "" {
				p.ServerRoom, p.ServerBuildingName = sroom, sb
				p.ServerLocation = FormatLocation(sroom, srk, su, sh)
				p.ServerLocationShort = FormatLocationShort(sroom, srk, su, sh)
			}
			if wrk != "" && wroom != "" {
				p.SwitchBuildingName = wb
				p.SwitchLocation = FormatLocation(wroom, wrk, wu, wh)
				p.SwitchLocationShort = FormatLocationShort(wroom, wrk, wu, wh)
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// queryInt chạy câu SELECT trả về một số nguyên.
func queryInt(ctx context.Context, q Querier, query string, args ...any) (int, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var n int
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}
