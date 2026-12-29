package domain

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Nhập sheet Site, Building, DC-Hall, Rack, Zone, VLAN, Cụm switch.

func lowerKey(parts ...string) string {
	for i := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(parts[i]))
	}
	return strings.Join(parts, "\x00")
}

type roomRef struct {
	id             int64
	code, kind     string
	buildingID     int64
	site, building string
}

// locIndex tra Site / Building / DC-Hall theo tên (không phân biệt hoa thường), đọc trong transaction import.
type locIndex struct {
	sites           map[string]idName   // tên site
	buildings       map[string]idName   // site + tên building
	buildingsByName map[string][]idName // tên building (để đoán khi không ghi site)
	buildingSite    map[int64]string    // building id → tên site
	rooms           map[string]roomRef  // mã DC/Hall
}

func loadLocIndex(ctx context.Context, tx *sql.Tx) (*locIndex, error) {
	ix := &locIndex{sites: map[string]idName{}, buildings: map[string]idName{}, buildingsByName: map[string][]idName{},
		buildingSite: map[int64]string{}, rooms: map[string]roomRef{}}
	sites, err := queryIDNames(ctx, tx, `SELECT id, name FROM sites`)
	if err != nil {
		return nil, err
	}
	for _, s := range sites {
		ix.sites[lowerKey(s.name)] = s
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id, b.name, s.name FROM buildings b JOIN sites s ON s.id = b.site_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var b idName
		var site string
		if err := rows.Scan(&b.id, &b.name, &site); err != nil {
			rows.Close()
			return nil, err
		}
		ix.buildings[lowerKey(site, b.name)] = b
		ix.buildingsByName[lowerKey(b.name)] = append(ix.buildingsByName[lowerKey(b.name)], b)
		ix.buildingSite[b.id] = site
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, `
SELECT rm.id, rm.code, rm.kind, b.id, b.name, s.name FROM rooms rm JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r roomRef
		if err := rows.Scan(&r.id, &r.code, &r.kind, &r.buildingID, &r.building, &r.site); err != nil {
			rows.Close()
			return nil, err
		}
		ix.rooms[lowerKey(r.code)] = r
	}
	return ix, closeRows(rows)
}

// building tìm building theo site + tên; site trống thì building phải là duy nhất theo tên.
func (ix *locIndex) building(site, name string) (idName, string) {
	if site != "" {
		if _, ok := ix.sites[lowerKey(site)]; !ok {
			return idName{}, fmt.Sprintf("Site %q chưa có (thêm ở sheet Site)", site)
		}
		b, ok := ix.buildings[lowerKey(site, name)]
		if !ok {
			return idName{}, fmt.Sprintf("Site %s chưa có building %q (thêm ở sheet Building)", site, name)
		}
		return b, ""
	}
	list := ix.buildingsByName[lowerKey(name)]
	switch len(list) {
	case 0:
		return idName{}, fmt.Sprintf("Building %q chưa có (thêm ở sheet Building)", name)
	case 1:
		return list[0], ""
	}
	return idName{}, fmt.Sprintf("Có %d building tên %q ở các site khác nhau: ghi thêm cột Site", len(list), name)
}

// ---------- Site ----------

func (im *importer) sheetSites(rows []SheetRow) error {
	type site struct {
		id      int64
		name    string
		voltage float64
	}
	cur := map[string]site{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, name, voltage_v FROM sites`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var s site
		if err := rs.Scan(&s.id, &s.name, &s.voltage); err != nil {
			rs.Close()
			return err
		}
		cur[lowerKey(s.name)] = s
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetSite, rows, func(in SheetRow) (string, string, string) {
		n := in.get(hName)
		if n == "" {
			return "", "", "Thiếu tên site"
		}
		return n, lowerKey(n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		var errs []string
		s, ok := cur[lowerKey(in.get(hName))]
		if !ok {
			v := floatCell(hVoltage, in.get(hVoltage), 0, &errs)
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			shown := v
			if shown == 0 {
				shown = defaultVoltage
			}
			r.Changes = []string{fmt.Sprintf("Điện áp %s V", fmtNum(shown))}
			return im.apply(r, ImportCreate, func() error {
				_, err := createSite(im.ctx, im.tx, im.actor, SiteUpdate{Name: in.get(hName), VoltageV: v})
				return err
			})
		}
		r.Key = s.name
		v := floatCell(hVoltage, in.get(hVoltage), s.voltage, &errs)
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		if v == s.voltage {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = []string{change("Điện áp (V)", fmtNum(s.voltage), fmtNum(v))}
		return im.apply(r, ImportUpdate, func() error {
			return updateSite(im.ctx, im.tx, im.actor, s.id, SiteUpdate{Name: s.name, VoltageV: v})
		})
	})
}

// ---------- Building ----------

func (im *importer) sheetBuildings(rows []SheetRow) error {
	ix, err := loadLocIndex(im.ctx, im.tx)
	if err != nil {
		return err
	}
	type bInfo struct{ address, desc sql.NullString }
	info := map[int64]bInfo{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, address, description FROM buildings`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var id int64
		var b bInfo
		if err := rs.Scan(&id, &b.address, &b.desc); err != nil {
			rs.Close()
			return err
		}
		info[id] = b
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetBuilding, rows, func(in SheetRow) (string, string, string) {
		s, n := in.get(hSite), in.get(hName)
		if s == "" || n == "" {
			return s + " / " + n, "", "Cần cả Site và Tên building"
		}
		return s + " / " + n, lowerKey(s, n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		site, name := in.get(hSite), in.get(hName)
		siteRef, okSite := ix.sites[lowerKey(site)]
		if !okSite {
			r.Errors = append(r.Errors, fmt.Sprintf("Site %q chưa có (thêm ở sheet Site)", site))
			return nil
		}
		b, ok := ix.buildings[lowerKey(site, name)]
		if !ok {
			addr, _ := textField(in.get(hAddress), "")
			desc, _ := textField(in.get(hDesc), "")
			if addr != "" {
				r.Changes = append(r.Changes, "Địa chỉ: "+addr)
			}
			if desc != "" {
				r.Changes = append(r.Changes, "Mô tả: "+desc)
			}
			return im.apply(r, ImportCreate, func() error {
				_, err := createBuilding(im.ctx, im.tx, im.actor, BuildingCreate{SiteID: siteRef.id, Name: name, Address: strPtr(addr), Description: strPtr(desc)})
				return err
			})
		}
		r.Key = siteRef.name + " / " + b.name
		old := info[b.id]
		addr, ca := textField(in.get(hAddress), old.address.String)
		desc, cd := textField(in.get(hDesc), old.desc.String)
		if !ca && !cd {
			r.Action = ImportUnchanged
			return nil
		}
		var d diffList
		d.add("Địa chỉ", old.address.String, addr)
		d.add("Mô tả", old.desc.String, desc)
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			return updateBuilding(im.ctx, im.tx, im.actor, b.id, BuildingUpdate{Name: b.name, Address: strPtr(addr), Description: strPtr(desc)})
		})
	})
}

// ---------- DC/Hall ----------

func roomKindCell(cell string, errs *[]string) string {
	switch {
	case cell == "":
		return ""
	case strings.EqualFold(cell, roomKindDC):
		return roomKindDC
	case strings.EqualFold(cell, roomKindHall):
		return roomKindHall
	}
	*errs = append(*errs, fmt.Sprintf("Loại phải là DC hoặc Hall, đang là %q", cell))
	return ""
}

func (im *importer) sheetRooms(rows []SheetRow) error {
	ix, err := loadLocIndex(im.ctx, im.tx)
	if err != nil {
		return err
	}
	return im.keyedRows(SheetRoom, rows, func(in SheetRow) (string, string, string) {
		c := in.get(hCode)
		if c == "" {
			return "", "", "Thiếu mã DC/Hall"
		}
		return c, lowerKey(c), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		var errs []string
		kind := roomKindCell(in.get(hKind), &errs)
		site, bld := in.get(hSite), in.get(hBuilding)
		var b idName
		if site != "" || bld != "" {
			if site == "" || bld == "" {
				errs = append(errs, "Cần cả Site và Building (hoặc để trống cả hai để giữ nguyên)")
			} else if bb, msg := ix.building(site, bld); msg != "" {
				errs = append(errs, msg)
			} else {
				b = bb
			}
		}
		cur, ok := ix.rooms[lowerKey(in.get(hCode))]
		if !ok {
			if kind == "" && in.get(hKind) == "" {
				errs = append(errs, "DC/Hall mới: thiếu Loại (DC/Hall)")
			}
			if site == "" && bld == "" {
				errs = append(errs, "DC/Hall mới: cần Site và Building")
			}
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			r.Changes = []string{fmt.Sprintf("%s thuộc %s / %s", kind, ix.buildingSite[b.id], b.name)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createRoom(im.ctx, im.tx, im.actor, RoomInput{Code: in.get(hCode), Kind: kind, BuildingID: b.id})
				return err
			})
		}
		r.Key = cur.code
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		next := RoomInput{Code: cur.code, Kind: cur.kind, BuildingID: cur.buildingID}
		if kind != "" {
			next.Kind = kind
		}
		if b.id != 0 {
			next.BuildingID = b.id
		}
		var d diffList
		d.add("Loại", cur.kind, next.Kind)
		d.add("Building", cur.site+" / "+cur.building, ix.buildingSite[next.BuildingID]+" / "+buildingName(ix, next.BuildingID, cur))
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error { return updateRoom(im.ctx, im.tx, im.actor, cur.id, next) })
	})
}

func buildingName(ix *locIndex, id int64, cur roomRef) string {
	if id == cur.buildingID {
		return cur.building
	}
	for _, b := range ix.buildings {
		if b.id == id {
			return b.name
		}
	}
	return "?"
}

// ---------- Rack ----------

func (im *importer) sheetRacks(rows []SheetRow) error {
	ix, err := loadLocIndex(im.ctx, im.tx)
	if err != nil {
		return err
	}
	type rack struct {
		id     int64
		room   string
		code   string
		uCount int
		limitW float64
	}
	racks := map[string]rack{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT k.id, rm.code, k.code, k.u_count, k.power_limit_w FROM racks k JOIN rooms rm ON rm.id = k.room_id`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var k rack
		if err := rs.Scan(&k.id, &k.room, &k.code, &k.uCount, &k.limitW); err != nil {
			rs.Close()
			return err
		}
		racks[lowerKey(k.room, k.code)] = k
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetRack, rows, func(in SheetRow) (string, string, string) {
		room, code := in.get(hRoom), in.get(hRack)
		if room == "" || code == "" {
			return room + "." + code, "", "Cần cả DC/Hall và Rack"
		}
		return room + "." + code, lowerKey(room, code), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		var errs []string
		k, ok := racks[lowerKey(in.get(hRoom), in.get(hRack))]
		if !ok {
			room, okRoom := ix.rooms[lowerKey(in.get(hRoom))]
			if !okRoom {
				errs = append(errs, fmt.Sprintf("DC/Hall %q chưa có (thêm ở sheet DC-Hall)", in.get(hRoom)))
			}
			u := intCell(hUCount, in.get(hUCount), 0, &errs)
			limit := floatCell(hLimit, in.get(hLimit), 0, &errs)
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			return im.apply(r, ImportCreate, func() error {
				code, err := cleanCode(in.get(hRack), "rack")
				if err != nil {
					return err
				}
				u, limit, err := cleanRackSpec(u, limit)
				if err != nil {
					return err
				}
				r.Changes = []string{fmt.Sprintf("%dU, ngưỡng %s W", u, fmtNum(limit))}
				_, err = insertRack(im.ctx, im.tx, im.actor, room.id, room.code, code, u, limit)
				return err
			})
		}
		r.Key = k.room + "." + k.code
		u := intCell(hUCount, in.get(hUCount), k.uCount, &errs)
		limit := floatCell(hLimit, in.get(hLimit), k.limitW, &errs)
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		var d diffList
		d.add("Số U", fmt.Sprint(k.uCount), fmt.Sprint(u))
		d.add("Ngưỡng (W)", fmtNum(k.limitW), fmtNum(limit))
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			return updateRack(im.ctx, im.tx, im.actor, k.id, RackUpdate{Code: k.code, UCount: u, PowerLimitW: limit})
		})
	})
}

// ---------- Zone ----------

type zoneRef struct {
	id   int64
	name string
	dmz  bool
	note string
}

func (im *importer) loadZones() (map[string]zoneRef, error) {
	out := map[string]zoneRef{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, name, is_dmz, coalesce(note, '') FROM zones`)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var z zoneRef
		if err := rs.Scan(&z.id, &z.name, &z.dmz, &z.note); err != nil {
			rs.Close()
			return nil, err
		}
		out[lowerKey(z.name)] = z
	}
	return out, closeRows(rs)
}

func (im *importer) sheetZones(rows []SheetRow) error {
	zones, err := im.loadZones()
	if err != nil {
		return err
	}
	return im.keyedRows(SheetZone, rows, func(in SheetRow) (string, string, string) {
		n := in.get(hName)
		if n == "" {
			return "", "", "Thiếu tên zone"
		}
		return n, lowerKey(n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		var errs []string
		z, ok := zones[lowerKey(in.get(hName))]
		if !ok {
			dmz := boolCell(hDMZ, in.get(hDMZ), true, &errs)
			note, _ := textField(in.get(hNote), "")
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			r.Changes = []string{"DMZ: " + yesNo(dmz)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createZone(im.ctx, im.tx, im.actor, ZoneSave{Name: in.get(hName), DMZ: dmz, Note: note})
				return err
			})
		}
		r.Key = z.name
		dmz := boolCell(hDMZ, in.get(hDMZ), z.dmz, &errs)
		note, _ := textField(in.get(hNote), z.note)
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		var d diffList
		d.add("DMZ", yesNo(z.dmz), yesNo(dmz))
		d.add("Ghi chú", z.note, note)
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			return updateZone(im.ctx, im.tx, im.actor, z.id, ZoneSave{Name: z.name, DMZ: dmz, Note: note})
		})
	})
}

// ---------- VLAN ----------

func vlanKindText(public, local bool, zone string) string {
	kind := vlanKindZone
	switch {
	case public:
		kind = vlanKindPublic
	case local:
		kind = vlanKindLocal
	}
	if zone == "" {
		return kind
	}
	if kind == vlanKindZone {
		return kind + " " + zone
	}
	return kind + " (zone " + zone + ")"
}

func (im *importer) sheetVLANs(rows []SheetRow) error {
	zones, err := im.loadZones()
	if err != nil {
		return err
	}
	type vlan struct {
		id            int64
		title         string
		public, local bool
		zoneID        *int64
		zone          string
		label, note   string
	}
	vlans := map[int]vlan{}
	rs, err := im.tx.QueryContext(im.ctx, `
SELECT v.id, v.vlan_no, v.name, v.is_public, v.is_local, v.zone_id, coalesce(z.name, ''), coalesce(v.label, ''), coalesce(v.note, '')
  FROM vlans v LEFT JOIN zones z ON z.id = v.zone_id`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var v vlan
		var no int
		if err := rs.Scan(&v.id, &no, &v.title, &v.public, &v.local, &v.zoneID, &v.zone, &v.label, &v.note); err != nil {
			rs.Close()
			return err
		}
		vlans[no] = v
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetVLAN, rows, func(in SheetRow) (string, string, string) {
		c := in.get(hVLAN)
		no, ok := ParseVLANNo(c)
		if !ok {
			return c, "", fmt.Sprintf("VLAN %q không hợp lệ: ghi số 1–4094, ví dụ 200", c)
		}
		return fmt.Sprint(no), fmt.Sprint(no), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		no, _ := ParseVLANNo(in.get(hVLAN))
		cur, exists := vlans[no]
		next := cur
		kind, zoneCell := in.get(hKind), in.get(hZone)
		if kind == "" && zoneCell != "" && zoneCell != ClearMark {
			kind = vlanKindZone
		}
		switch {
		case kind == "":
			if !exists {
				r.Errors = append(r.Errors, "VLAN mới: thiếu Loại (Public / Local / Zone)")
			}
		case strings.EqualFold(kind, vlanKindPublic), strings.EqualFold(kind, vlanKindLocal):
			// Zone tùy chọn: trống = giữ zone cũ, "-" = bỏ zone (Public không dùng zone DMZ — domain chặn).
			next.public, next.local = strings.EqualFold(kind, vlanKindPublic), strings.EqualFold(kind, vlanKindLocal)
			switch {
			case zoneCell == ClearMark:
				next.zoneID, next.zone = nil, ""
			case zoneCell != "":
				z, ok := zones[lowerKey(zoneCell)]
				if !ok {
					r.Errors = append(r.Errors, fmt.Sprintf("Zone %q chưa có (thêm ở sheet Zone)", zoneCell))
				} else {
					id := z.id
					next.zoneID, next.zone = &id, z.name
				}
			}
		case strings.EqualFold(kind, vlanKindZone):
			next.public, next.local = false, false
			switch {
			case zoneCell == "" || zoneCell == ClearMark:
				if cur.zoneID == nil {
					r.Errors = append(r.Errors, "Loại Zone: ghi tên zone ở cột Zone")
				}
			default:
				z, ok := zones[lowerKey(zoneCell)]
				if !ok {
					r.Errors = append(r.Errors, fmt.Sprintf("Zone %q chưa có (thêm ở sheet Zone)", zoneCell))
				} else {
					id := z.id
					next.zoneID, next.zone = &id, z.name
				}
			}
		default:
			r.Errors = append(r.Errors, fmt.Sprintf("Loại phải là Public, Local hoặc Zone, đang là %q", kind))
		}
		if t := in.get(hName); t != "" && t != ClearMark {
			next.title = strings.Join(strings.Fields(t), " ")
		}
		if next.title == "" {
			r.Errors = append(r.Errors, "VLAN mới: thiếu Tên VLAN")
		}
		next.label, _ = textField(in.get(hLabel), cur.label)
		next.note, _ = textField(in.get(hNote), cur.note)
		if len(r.Errors) > 0 {
			return nil
		}
		save := VLANSave{No: no, Title: next.title, Public: next.public, Local: next.local, ZoneID: next.zoneID, Label: next.label, Note: next.note}
		if !exists {
			r.Changes = []string{vlanKindText(next.public, next.local, next.zone)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createVLAN(im.ctx, im.tx, im.actor, save)
				return err
			})
		}
		var d diffList
		d.add("Tên", cur.title, next.title)
		d.add("Loại", vlanKindText(cur.public, cur.local, cur.zone), vlanKindText(next.public, next.local, next.zone))
		d.add("Nhãn", cur.label, next.label)
		d.add("Ghi chú", cur.note, next.note)
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error { return updateVLAN(im.ctx, im.tx, im.actor, cur.id, save) })
	})
}

// ---------- Cụm switch ----------

// pickLocation đọc 3 ô Site / Building / DC-Hall: given = false khi cả ba trống (giữ nguyên);
// toàn "-" → bỏ vị trí (LocationPick rỗng).
func pickLocation(ix *locIndex, site, bld, room string) (pick LocationPick, given bool, errs []string) {
	cells := []string{site, bld, room}
	empty, clear := true, true
	for _, c := range cells {
		if c != "" {
			empty = false
		}
		if c != "" && c != ClearMark {
			clear = false
		}
	}
	if empty {
		return pick, false, nil
	}
	if clear {
		return pick, true, nil
	}
	for i, c := range cells {
		if c == ClearMark {
			cells[i] = ""
		}
	}
	site, bld, room = cells[0], cells[1], cells[2]
	if site != "" {
		s, ok := ix.sites[lowerKey(site)]
		if !ok {
			errs = append(errs, fmt.Sprintf("Site %q chưa có", site))
		} else {
			pick.SiteID = &s.id
		}
	}
	if bld != "" {
		if b, msg := ix.building(site, bld); msg != "" {
			errs = append(errs, msg)
		} else {
			pick.BuildingID = &b.id
		}
	}
	if room != "" {
		rm, ok := ix.rooms[lowerKey(room)]
		if !ok {
			errs = append(errs, fmt.Sprintf("DC/Hall %q chưa có", room))
		} else {
			pick.RoomID = &rm.id
		}
	}
	return pick, true, errs
}

func (im *importer) sheetClusters(rows []SheetRow) error {
	ix, err := loadLocIndex(im.ctx, im.tx)
	if err != nil {
		return err
	}
	type cluster struct {
		id   int64
		name string
		note string
		pick LocationPick
	}
	clusters := map[string]cluster{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, name, coalesce(note, ''), site_id, building_id, room_id FROM switch_clusters`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var c cluster
		if err := rs.Scan(&c.id, &c.name, &c.note, &c.pick.SiteID, &c.pick.BuildingID, &c.pick.RoomID); err != nil {
			rs.Close()
			return err
		}
		clusters[lowerKey(c.name)] = c
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetCluster, rows, func(in SheetRow) (string, string, string) {
		n := in.get(hName)
		if n == "" {
			return "", "", "Thiếu tên cụm"
		}
		return n, lowerKey(n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		pick, given, errs := pickLocation(ix, in.get(hSite), in.get(hBuilding), in.get(hRoom))
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		// Nhãn vị trí mới (kiểm phân bậc luôn ở đây để báo lỗi trước khi ghi).
		newLoc, err := resolveLocation(im.ctx, im.tx, pick)
		if msg, isRule := ruleMsg(err); isRule {
			r.Errors = append(r.Errors, msg)
			return nil
		} else if err != nil {
			return err
		}
		c, ok := clusters[lowerKey(in.get(hName))]
		if !ok {
			note, _ := textField(in.get(hNote), "")
			r.Changes = []string{"Vị trí: " + locText(newLoc.label)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createCluster(im.ctx, im.tx, im.actor, ClusterSave{Name: in.get(hName), Note: note, LocationPick: pick})
				return err
			})
		}
		r.Key = c.name
		curLoc, err := resolveLocation(im.ctx, im.tx, c.pick)
		if err != nil {
			return err
		}
		if !given {
			pick, newLoc = c.pick, curLoc
		}
		note, _ := textField(in.get(hNote), c.note)
		var d diffList
		d.add("Vị trí", locText(curLoc.label), locText(newLoc.label))
		d.add("Ghi chú", c.note, note)
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			return updateCluster(im.ctx, im.tx, im.actor, c.id, ClusterSave{Name: c.name, Note: note, LocationPick: pick})
		})
	})
}
