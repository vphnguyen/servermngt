package domain

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
)

// ExportSheets đọc dữ liệu hiện có cho các sheet mới (file "Excel kèm dữ liệu"): sheet → dòng, mỗi dòng theo
// đúng thứ tự cột trong ExtraSheets. Nhập lại file vừa xuất không tạo thay đổi nào.
func ExportSheets(ctx context.Context, q Querier) (map[string][][]string, error) {
	out := map[string][][]string{}
	queries := []struct {
		sheet string
		sql   string
	}{
		{SheetSite, `SELECT name, voltage_v FROM sites ORDER BY name`},
		{SheetBuilding, `SELECT s.name, b.name, coalesce(b.address, ''), coalesce(b.description, '')
  FROM buildings b JOIN sites s ON s.id = b.site_id ORDER BY s.name, b.name`},
		{SheetRoom, `SELECT rm.code, rm.kind, s.name, b.name
  FROM rooms rm JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id ORDER BY rm.code`},
		{SheetRack, `SELECT rm.code, k.code, k.u_count, k.power_limit_w FROM racks k JOIN rooms rm ON rm.id = k.room_id
  ORDER BY rm.code, length(k.code), k.code`},
		{SheetZone, `SELECT name, CASE WHEN is_dmz = 1 THEN '` + cellYes + `' ELSE '` + cellNo + `' END, coalesce(note, '') FROM zones ORDER BY name`},
		{SheetVLAN, `SELECT v.vlan_no, v.name, CASE WHEN v.is_public = 1 THEN '` + vlanKindPublic + `' WHEN v.is_local = 1 THEN '` + vlanKindLocal + `' ELSE '` + vlanKindZone + `' END,
       coalesce(z.name, ''), coalesce(v.label, ''), coalesce(v.note, '')
  FROM vlans v LEFT JOIN zones z ON z.id = v.zone_id ORDER BY v.vlan_no`},
		{SheetCluster, `SELECT c.name, coalesce(cs.name, ''), coalesce(cb.name, ''), coalesce(crm.code, ''), coalesce(c.note, '')
  FROM switch_clusters c ` + clusterLocationSQL + ` ORDER BY c.name`},
		{SheetSwitchModel, `SELECT name, ports, member_count, u_height, coalesce(port_type, ''), port_rows FROM switch_models ORDER BY name`},
		{SheetServerModel, `SELECT name, coalesce(description, ''), u_height, psu_count, psu_watt, load_factor FROM server_models ORDER BY name`},
		{SheetModelPort, `SELECT m.name, p.name, p.kind, p.speed, coalesce(p.port_type, '')
  FROM server_model_ports p JOIN server_models m ON m.id = p.model_id ORDER BY m.name, p.kind = 'Mgmt', length(p.name), p.name`},
		{SheetSwitch, `SELECT sw.name, m.member_no, coalesce(cl.name, ''), sm.name, rm.code, k.code, m.u_start
  FROM switch_members m JOIN switches sw ON sw.id = m.switch_id JOIN switch_models sm ON sm.id = sw.model_id
  LEFT JOIN switch_clusters cl ON cl.id = sw.cluster_id JOIN racks k ON k.id = m.rack_id JOIN rooms rm ON rm.id = k.room_id
 ORDER BY sw.name, m.member_no`},
		{SheetSwitchPort, `SELECT sw.name, m.member_no || '/0/' || p.port_no, '` + cellYes + `', coalesce(p.unusable_reason, '')
  FROM switch_ports p JOIN switch_members m ON m.id = p.member_id JOIN switches sw ON sw.id = m.switch_id
 WHERE p.unusable = 1 ORDER BY sw.name, m.member_no, p.port_no`},
		{SheetIP, `SELECT i.address, r.cidr, coalesce(s.serial, ''), i.status, coalesce(i.mac, ''), coalesce(i.owner, ''),
       coalesce(i.hostname, ''), coalesce(i.note, '')
  FROM ips i JOIN ip_ranges r ON r.id = i.range_id LEFT JOIN servers s ON s.id = i.server_id`},
	}
	for _, qq := range queries {
		rows, err := queryCells(ctx, q, qq.sql)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", qq.sheet, err)
		}
		out[qq.sheet] = rows
	}
	// Hệ số tải: lưu 0.35, hiện phần trăm 35.
	for _, row := range out[SheetServerModel] {
		if v, ok := parseNum(row[5]); ok && row[5] != "" {
			row[5] = loadPercent(&v)
		}
	}
	// IP: xếp theo địa chỉ (chuỗi không xếp đúng thứ tự số).
	ips := out[SheetIP]
	sort.SliceStable(ips, func(a, b int) bool { return addrLess(ips[a][0], ips[b][0]) })

	// Đấu nối: lỗ hiển thị kèm tiền tố tốc độ (xe-0/0/1).
	rows, err := q.QueryContext(ctx, `
SELECT s.serial, tp.name, tp.speed, sw.name, m.member_no, p.port_no
  FROM connections c JOIN servers s ON s.id = c.server_id
  JOIN server_model_ports tp ON tp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id JOIN switch_members m ON m.id = p.member_id JOIN switches sw ON sw.id = m.switch_id
 ORDER BY s.serial, tp.kind = 'Mgmt', length(tp.name), tp.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cables := [][]string{}
	for rows.Next() {
		var serial, port, speed, sw string
		var member, no int
		if err := rows.Scan(&serial, &port, &speed, &sw, &member, &no); err != nil {
			return nil, err
		}
		cables = append(cables, []string{serial, port, sw, DisplayPort(member, no, speed)})
	}
	out[SheetCable] = cables
	return out, rows.Err()
}

// queryCells đọc mọi cột thành chuỗi (NULL → "", số thực bỏ ".0").
func queryCells(ctx context.Context, q Querier, query string) ([][]string, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := [][]string{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			switch x := v.(type) {
			case nil:
			case int64:
				row[i] = strconv.FormatInt(x, 10)
			case float64:
				row[i] = fmtNum(x)
			case []byte:
				row[i] = string(x)
			case string:
				row[i] = x
			case sql.NullString:
				row[i] = x.String
			default:
				row[i] = fmt.Sprint(x)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
