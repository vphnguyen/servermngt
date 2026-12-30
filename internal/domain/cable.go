package domain

import (
	"context"
	"database/sql"
	"errors"
)

// CableEnd là một đầu dây: thiết bị đặt ở Building / DC-Hall / Rack / U, và tên port.
// Rack = "" khi chưa có vị trí (dùng Device thay tọa độ).
type CableEnd struct {
	Building string
	Room     string
	Rack     string
	UStart   int
	UHeight  int
	Port     string
	Device   string // serial / tên switch, dùng khi chưa có vị trí
}

func (e CableEnd) coord(withRoom, withBuilding bool) string {
	if e.Rack == "" || e.Room == "" {
		return e.Device
	}
	s := e.Rack + "." + FormatUnits(e.UStart, e.UHeight)
	if withRoom {
		s = e.Room + "." + s
	}
	if withBuilding && e.Building != "" {
		s = e.Building + "." + s
	}
	return s
}

// FormatCable hiện một dây (quyết định 2026-12-31):
//   - server và switch cùng Building + DC/Hall: "(HCM02.L03_01): F1.U3_6.port0 <---> F1.U40.et-0/0/2"
//   - khác DC/Hall: tọa độ đầy đủ, không có "(…):": "L03_01.F1.U3_6.port0 <---> L04_02.F7.U40.et-0/0/2"
//     (khác Building thì thêm Building vào đầu mỗi tọa độ).
//
// Chữ ghi ở server (lịch sử, mục cần chuẩn hóa) luôn dùng tọa độ đầy đủ U4_7; web tự định dạng theo Settings.
func FormatCable(srv, sw CableEnd) string {
	located := srv.Rack != "" && srv.Room != "" && sw.Rack != "" && sw.Room != ""
	if located && srv.Room == sw.Room && srv.Building == sw.Building {
		head := srv.Room
		if srv.Building != "" {
			head = srv.Building + "." + srv.Room
		}
		return "(" + head + "): " + srv.coord(false, false) + "." + srv.Port + " <---> " + sw.coord(false, false) + "." + sw.Port
	}
	withB := srv.Building != sw.Building
	return srv.coord(true, withB) + "." + srv.Port + " <---> " + sw.coord(true, withB) + "." + sw.Port
}

// cableSelect: các cột của một dây (c = connections), đủ để dựng FormatCable. Dùng với scanCable.
const cableSelect = `
SELECT c.id, tp.name, tp.kind, tp.speed, sw.name, m.member_no, p.port_no,
       s.serial, coalesce(sb.name, ''), coalesce(srm.code, ''), coalesce(srk.code, ''), coalesce(s.u_start, 0), smo.u_height,
       coalesce(wb.name, ''), coalesce(wrm.code, ''), coalesce(wrk.code, ''), coalesce(m.u_start, 0), coalesce(m.u_height, 1)
  FROM connections c
  JOIN servers s ON s.id = c.server_id
  JOIN server_models smo ON smo.id = s.model_id
  JOIN server_model_ports tp ON tp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
  LEFT JOIN racks srk ON srk.id = s.rack_id
  LEFT JOIN rooms srm ON srm.id = srk.room_id
  LEFT JOIN buildings sb ON sb.id = srm.building_id
  LEFT JOIN racks wrk ON wrk.id = m.rack_id
  LEFT JOIN rooms wrm ON wrm.id = wrk.room_id
  LEFT JOIN buildings wb ON wb.id = wrm.building_id`

type rowScanner interface{ Scan(dest ...any) error }

func scanCable(r rowScanner) (cableRow, error) {
	var (
		c        cableRow
		srv, sw  CableEnd
		swDevice string
	)
	if err := r.Scan(&c.id, &c.port, &c.kind, &c.speed, &swDevice, &c.member, &c.num,
		&srv.Device, &srv.Building, &srv.Room, &srv.Rack, &srv.UStart, &srv.UHeight,
		&sw.Building, &sw.Room, &sw.Rack, &sw.UStart, &sw.UHeight); err != nil {
		return c, err
	}
	c.switchName = swDevice
	srv.Port = c.port
	sw.Device = swDevice
	sw.Port = DisplayPort(c.member, c.num, c.speed)
	c.label = FormatCable(srv, sw)
	return c, nil
}

// cableLabel trả về nhãn dây đang cắm ở port modelPortID của server (ErrNotFound nếu chưa cắm).
func cableLabel(ctx context.Context, tx *sql.Tx, serverID, modelPortID int64) (string, error) {
	c, err := scanCable(tx.QueryRowContext(ctx, cableSelect+` WHERE c.server_id = ? AND c.model_port_id = ?`, serverID, modelPortID))
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return c.label, err
}
