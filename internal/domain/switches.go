package domain

import (
	"context"
	"database/sql"
)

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
	PortsUnused int     `json:"portsUnusable"` // port đặt "không dùng"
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
       s.id, s.serial, s.name, tp.name, tp.speed
  FROM switch_ports p
  JOIN switch_members m ON m.id = p.member_id
  LEFT JOIN connections c ON c.switch_port_id = p.id
  LEFT JOIN servers s ON s.id = c.server_id
  LEFT JOIN server_template_ports tp ON tp.id = c.template_port_id
 WHERE m.switch_id = ?
 ORDER BY m.member_no, p.port_no`, switchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SwitchPort{}
	for rows.Next() {
		var (
			p                      SwitchPort
			serial, name, tpn, spd sql.NullString
		)
		if err := rows.Scan(&p.ID, &p.Member, &p.PortNo, &p.Unusable, &p.UnusableReason,
			&p.ServerID, &serial, &name, &tpn, &spd); err != nil {
			return nil, err
		}
		p.Name = DisplayPort(p.Member, p.PortNo, spd.String)
		if p.ServerID != nil {
			p.Server = serverLabel(serial.String, name)
			p.ServerPort = tpn.String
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

func serverLabel(serial string, name sql.NullString) string {
	if name.Valid && name.String != "" {
		return name.String + " (" + serial + ")"
	}
	return serial
}
