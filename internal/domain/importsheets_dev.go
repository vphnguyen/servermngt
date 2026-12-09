package domain

import (
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Nhập sheet Model switch, Model server, Port model server, Switch, Lỗ switch, Đấu nối, IP.

// ruleMsg tách lời báo của lỗi quy tắc.
func ruleMsg(err error) (string, bool) {
	var re *RuleError
	if errors.As(err, &re) {
		return re.Msg, true
	}
	return "", false
}

// ---------- Model switch ----------

func (im *importer) sheetSwitchModels(rows []SheetRow) error {
	type model struct {
		id                                int64
		name                              string
		portType                          *string
		portRows, ports, members, uHeight int
	}
	models := map[string]model{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, name, port_type, port_rows, ports, member_count, u_height FROM switch_models`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var m model
		if err := rs.Scan(&m.id, &m.name, &m.portType, &m.portRows, &m.ports, &m.members, &m.uHeight); err != nil {
			rs.Close()
			return err
		}
		models[lowerKey(m.name)] = m
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	return im.keyedRows(SheetSwitchModel, rows, func(in SheetRow) (string, string, string) {
		n := in.get(hName)
		if n == "" {
			return "", "", "Thiếu tên model"
		}
		return n, lowerKey(n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		var errs []string
		m, ok := models[lowerKey(in.get(hName))]
		if !ok {
			req := SwitchModelCreate{
				Name:        in.get(hName),
				Ports:       intCell(hPorts, in.get(hPorts), 0, &errs),
				MemberCount: intCell(hMembers, in.get(hMembers), 0, &errs),
				UHeight:     intCell(hUCount, in.get(hUCount), 0, &errs),
				PortRows:    intCell(hPortRows, in.get(hPortRows), 0, &errs),
			}
			pt, _ := textField(in.get(hPortType), "")
			req.PortType = strPtr(pt)
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			r.Changes = []string{fmt.Sprintf("%d port × %d member, %dU mỗi member", req.Ports, req.MemberCount, req.UHeight)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createSwitchModel(im.ctx, im.tx, im.actor, req)
				return err
			})
		}
		r.Key = m.name
		if mc := intCell(hMembers, in.get(hMembers), m.members, &errs); mc != m.members {
			errs = append(errs, fmt.Sprintf("Không đổi số member qua import (model đang có %d member)", m.members))
		}
		req := SwitchModelUpdate{
			Name:     m.name,
			Ports:    intCell(hPorts, in.get(hPorts), m.ports, &errs),
			UHeight:  intCell(hUCount, in.get(hUCount), m.uHeight, &errs),
			PortRows: intCell(hPortRows, in.get(hPortRows), m.portRows, &errs),
		}
		pt, _ := textField(in.get(hPortType), ptrText(m.portType))
		req.PortType = strPtr(pt)
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		var d diffList
		d.add("Số port", fmt.Sprint(m.ports), fmt.Sprint(req.Ports))
		d.add("Số U", fmt.Sprint(m.uHeight), fmt.Sprint(req.UHeight))
		d.add("Số hàng port", fmt.Sprint(m.portRows), fmt.Sprint(req.PortRows))
		if !strings.EqualFold(ptrText(m.portType), pt) {
			d.add("Loại port", ptrText(m.portType), pt)
		}
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			imp, err := updateSwitchModel(im.ctx, im.tx, im.actor, m.id, req)
			if err == nil && imp.Switches > 0 {
				r.Changes = append(r.Changes, fmt.Sprintf("Áp dụng cho %d switch", imp.Switches))
			}
			return err
		})
	})
}

// ---------- Model server ----------

type serverModelRef struct {
	id      int64
	name    string
	desc    *string
	uHeight int
	psu     *int
	watt    *float64
	load    *float64
	ports   []ModelPort
}

func (m serverModelRef) update(ports []ModelPort) ServerModelUpdate {
	return ServerModelUpdate{Name: m.name, Description: m.desc, UHeight: m.uHeight, PSUCount: m.psu, PSUWatt: m.watt, LoadFactor: m.load, Ports: ports}
}

// loadServerModel đọc model server theo tên kèm port (nil nếu chưa có).
func (im *importer) loadServerModel(name string) (*serverModelRef, error) {
	var m serverModelRef
	err := im.tx.QueryRowContext(im.ctx, `
SELECT id, name, description, u_height, psu_count, psu_watt, load_factor FROM server_models WHERE lower(name) = lower(?)`, name).
		Scan(&m.id, &m.name, &m.desc, &m.uHeight, &m.psu, &m.watt, &m.load)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, name, kind, speed, port_type FROM server_model_ports WHERE model_id = ? ORDER BY id`, m.id)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var p ModelPort
		if err := rs.Scan(&p.ID, &p.Name, &p.Kind, &p.Speed, &p.PortType); err != nil {
			rs.Close()
			return nil, err
		}
		m.ports = append(m.ports, p)
	}
	return &m, closeRows(rs)
}

// loadCell đọc hệ số tải dạng phần trăm (35 = 0.35). Ô trống → cur, "-" → bỏ.
func loadCell(cell string, cur *float64, errs *[]string) *float64 {
	switch cell {
	case "":
		return cur
	case ClearMark:
		return nil
	}
	v, ok := parseNum(cell)
	if !ok {
		*errs = append(*errs, fmt.Sprintf("%s phải là số phần trăm 0–100, đang là %q", hLoad, cell))
		return cur
	}
	f := v / 100
	return &f
}

func impactNotes(imp ModelImpact) []string {
	var out []string
	if imp.ActiveServers > 0 {
		out = append(out, fmt.Sprintf("Áp dụng cho %d server đang lắp", imp.ActiveServers))
	}
	if imp.CablesRemoved > 0 {
		out = append(out, fmt.Sprintf("Gỡ %d dây", imp.CablesRemoved))
	}
	for _, rk := range imp.RacksOver {
		out = append(out, fmt.Sprintf("Rack %s vượt ngưỡng: %s / %s W", rk.Rack, fmtNum(rk.AfterW), fmtNum(rk.LimitW)))
	}
	return out
}

func (im *importer) sheetServerModels(rows []SheetRow) error {
	return im.keyedRows(SheetServerModel, rows, func(in SheetRow) (string, string, string) {
		n := in.get(hName)
		if n == "" {
			return "", "", "Thiếu tên model"
		}
		return n, lowerKey(n), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		m, err := im.loadServerModel(in.get(hName))
		if err != nil {
			return err
		}
		var errs []string
		if m == nil {
			desc, _ := textField(in.get(hDesc), "")
			req := ServerModelUpdate{
				Name:        in.get(hName),
				Description: strPtr(desc),
				UHeight:     intCell(hUCount, in.get(hUCount), 0, &errs),
				PSUCount:    optIntCell(hPSU, in.get(hPSU), nil, &errs),
				PSUWatt:     optFloatCell(hPSUWatt, in.get(hPSUWatt), nil, &errs),
				LoadFactor:  loadCell(in.get(hLoad), nil, &errs),
			}
			if r.Errors = errs; len(errs) > 0 {
				return nil
			}
			r.Changes = []string{fmt.Sprintf("%dU (khai báo port ở sheet %s)", req.UHeight, SheetModelPort)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createServerModel(im.ctx, im.tx, im.actor, req)
				return err
			})
		}
		r.Key = m.name
		next := *m
		desc, _ := textField(in.get(hDesc), ptrText(m.desc))
		next.desc = strPtr(desc)
		next.uHeight = intCell(hUCount, in.get(hUCount), m.uHeight, &errs)
		next.psu = optIntCell(hPSU, in.get(hPSU), m.psu, &errs)
		next.watt = optFloatCell(hPSUWatt, in.get(hPSUWatt), m.watt, &errs)
		next.load = loadCell(in.get(hLoad), m.load, &errs)
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		var d diffList
		d.add("Mô tả", ptrText(m.desc), desc)
		d.add("Số U", fmt.Sprint(m.uHeight), fmt.Sprint(next.uHeight))
		d.add("Số PSU", intPtrText(m.psu), intPtrText(next.psu))
		d.add("W mỗi PSU", floatPtrText(m.watt), floatPtrText(next.watt))
		d.add("Hệ số tải (%)", loadPercent(m.load), loadPercent(next.load))
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			imp, err := updateServerModel(im.ctx, im.tx, im.actor, m.id, next.update(m.ports))
			if err == nil {
				r.Changes = append(r.Changes, impactNotes(imp)...)
			}
			return err
		})
	})
}

// ---------- Port model server ----------

func (im *importer) sheetModelPorts(rows []SheetRow) error {
	return im.keyedRows(SheetModelPort, rows, func(in SheetRow) (string, string, string) {
		m, p := in.get(hModel), in.get(hPort)
		if m == "" || p == "" {
			return m + " / " + p, "", "Cần cả Model và Port"
		}
		return m + " / " + p, lowerKey(m, p), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		m, err := im.loadServerModel(in.get(hModel))
		if err != nil {
			return err
		}
		if m == nil {
			r.Errors = append(r.Errors, fmt.Sprintf("Model %q chưa có (thêm ở sheet %s)", in.get(hModel), SheetServerModel))
			return nil
		}
		ports := append([]ModelPort(nil), m.ports...)
		idx := -1
		for i, p := range ports {
			if strings.EqualFold(p.Name, in.get(hPort)) {
				idx = i
			}
		}
		var cur ModelPort
		if idx >= 0 {
			cur = ports[idx]
		} else {
			cur = ModelPort{Name: in.get(hPort)}
		}
		next := cur
		switch k := in.get(hKind); {
		case k == "":
			if idx < 0 {
				r.Errors = append(r.Errors, "Port mới: thiếu Loại (Data/Mgmt)")
			}
		case strings.EqualFold(k, "Data"):
			next.Kind = "Data"
		case strings.EqualFold(k, "Mgmt"):
			next.Kind = "Mgmt"
		default:
			r.Errors = append(r.Errors, fmt.Sprintf("Loại phải là Data hoặc Mgmt, đang là %q", k))
		}
		if s := in.get(hSpeed); s != "" {
			next.Speed = strings.ToUpper(s)
		} else if idx < 0 {
			r.Errors = append(r.Errors, "Port mới: thiếu Tốc độ (ví dụ 25G)")
		}
		pt, _ := textField(in.get(hPortType), ptrText(cur.PortType))
		next.PortType = strPtr(pt)
		if len(r.Errors) > 0 {
			return nil
		}
		r.Key = m.name + " / " + next.Name
		action := ImportCreate
		if idx < 0 {
			ports = append(ports, next)
			r.Changes = []string{strings.TrimSpace(fmt.Sprintf("%s %s %s", next.Kind, next.Speed, pt))}
		} else {
			action = ImportUpdate
			var d diffList
			d.add("Loại", cur.Kind, next.Kind)
			d.add("Tốc độ", cur.Speed, next.Speed)
			if !strings.EqualFold(ptrText(cur.PortType), pt) {
				d.add("Loại port", ptrText(cur.PortType), pt)
			}
			if len(d) == 0 {
				r.Action = ImportUnchanged
				return nil
			}
			ports[idx] = next
			r.Changes = d
		}
		return im.apply(r, action, func() error {
			imp, err := updateServerModel(im.ctx, im.tx, im.actor, m.id, m.update(ports))
			if err == nil {
				r.Changes = append(r.Changes, impactNotes(imp)...)
			}
			return err
		})
	})
}

// ---------- Switch ----------

type switchRowIn struct {
	in     SheetRow
	member int
	place  *Placement
}

func (im *importer) sheetSwitches(rows []SheetRow) error {
	racks := map[string]int64{}
	rs, err := im.tx.QueryContext(im.ctx, `SELECT k.id, rm.code, k.code FROM racks k JOIN rooms rm ON rm.id = k.room_id`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var id int64
		var room, code string
		if err := rs.Scan(&id, &room, &code); err != nil {
			rs.Close()
			return err
		}
		racks[lowerKey(room, code)] = id
	}
	if err := closeRows(rs); err != nil {
		return err
	}

	// Gom dòng theo tên switch, giữ thứ tự xuất hiện.
	var order []string
	groups := map[string][]switchRowIn{}
	for _, in := range rows {
		k := lowerKey(in.get(hName))
		if in.get(hName) == "" {
			im.add(ImportRowResult{Sheet: SheetSwitch, Row: in.Row, Errors: []string{"Thiếu tên switch"}})
			continue
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], switchRowIn{in: in})
	}
	for _, k := range order {
		if err := im.switchGroup(groups[k], racks); err != nil {
			return err
		}
	}
	return nil
}

// switchGroup xử lý mọi dòng (member) của một switch; kết quả ghi ở dòng đầu.
func (im *importer) switchGroup(g []switchRowIn, racks map[string]int64) error {
	first := g[0].in
	r := ImportRowResult{Sheet: SheetSwitch, Row: first.Row, Key: first.get(hName)}
	defer func() { im.add(r) }()
	if len(g) > 1 {
		rowsNo := make([]string, 0, len(g)-1)
		for _, x := range g[1:] {
			rowsNo = append(rowsNo, strconv.Itoa(x.in.Row))
		}
		r.Key += " (dòng " + strings.Join(rowsNo, ", ") + ")"
	}

	// Đọc từng dòng: member, vị trí; cụm và model phải thống nhất giữa các dòng.
	clusterCell, modelCell := "", ""
	seen := map[int]int{}
	for i := range g {
		x := &g[i]
		x.member = intCell(hMember, x.in.get(hMember), 0, &r.Errors)
		if prev, dup := seen[x.member]; dup {
			r.Errors = append(r.Errors, fmt.Sprintf("Member %d trùng ở dòng %d và %d", x.member, prev, x.in.Row))
		}
		seen[x.member] = x.in.Row
		for _, p := range []struct{ cell, what string }{{x.in.get(hCluster), "Cụm"}, {x.in.get(hModel), "Model"}} {
			dst := &clusterCell
			if p.what == "Model" {
				dst = &modelCell
			}
			if p.cell != "" {
				if *dst != "" && !strings.EqualFold(*dst, p.cell) {
					r.Errors = append(r.Errors, fmt.Sprintf("%s khác nhau giữa các dòng của cùng switch (%s, %s)", p.what, *dst, p.cell))
				}
				*dst = p.cell
			}
		}
		room, rack, u := x.in.get(hRoom), x.in.get(hRack), x.in.get(hUStart)
		switch {
		case room == "" && rack == "" && u == "":
		case room == "" || rack == "" || u == "":
			r.Errors = append(r.Errors, fmt.Sprintf("Dòng %d: cần đủ DC/Hall, Rack và U bắt đầu (hoặc để trống cả ba để giữ nguyên)", x.in.Row))
		default:
			id, ok := racks[lowerKey(room, rack)]
			if !ok {
				r.Errors = append(r.Errors, fmt.Sprintf("Rack %s.%s không tồn tại", room, rack))
			}
			n := intCell(hUStart, u, 0, &r.Errors)
			x.place = &Placement{RackID: id, UStart: n}
		}
	}

	// Cụm: "-" = không thuộc cụm.
	var clusterID *int64
	clusterName := ""
	if clusterCell != "" && clusterCell != ClearMark {
		var id int64
		err := im.tx.QueryRowContext(im.ctx, `SELECT id, name FROM switch_clusters WHERE lower(name) = lower(?)`, clusterCell).Scan(&id, &clusterName)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			r.Errors = append(r.Errors, fmt.Sprintf("Cụm %q chưa có (thêm ở sheet %s)", clusterCell, SheetCluster))
		case err != nil:
			return err
		default:
			clusterID = &id
		}
	}
	var modelID int64
	var modelName string
	var modelMembers int
	if modelCell != "" {
		err := im.tx.QueryRowContext(im.ctx, `SELECT id, name, member_count FROM switch_models WHERE lower(name) = lower(?)`, modelCell).
			Scan(&modelID, &modelName, &modelMembers)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			r.Errors = append(r.Errors, fmt.Sprintf("Model switch %q chưa có (thêm ở sheet %s)", modelCell, SheetSwitchModel))
		case err != nil:
			return err
		}
	}

	var cur struct {
		id        int64
		name      string
		clusterID sql.NullInt64
		cluster   sql.NullString
		modelID   int64
		model     string
	}
	err := im.tx.QueryRowContext(im.ctx, `
SELECT sw.id, sw.name, sw.cluster_id, cl.name, sw.model_id, m.name
  FROM switches sw JOIN switch_models m ON m.id = sw.model_id LEFT JOIN switch_clusters cl ON cl.id = sw.cluster_id
 WHERE lower(sw.name) = lower(?)`, first.get(hName)).Scan(&cur.id, &cur.name, &cur.clusterID, &cur.cluster, &cur.modelID, &cur.model)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if !exists {
		if modelCell == "" {
			r.Errors = append(r.Errors, "Switch mới: thiếu Model")
		}
		if len(r.Errors) > 0 {
			return nil
		}
		members := make([]Placement, max(modelMembers, 1))
		got := map[int]bool{}
		for _, x := range g {
			switch {
			case x.member < 0 || x.member >= len(members):
				r.Errors = append(r.Errors, fmt.Sprintf("Model %s có %d member (0–%d), không có member %d", modelName, len(members), len(members)-1, x.member))
			case x.place == nil:
				r.Errors = append(r.Errors, fmt.Sprintf("Switch mới: member %d cần DC/Hall, Rack, U bắt đầu", x.member))
			default:
				members[x.member], got[x.member] = *x.place, true
			}
		}
		for i := range members {
			if !got[i] && len(r.Errors) == 0 {
				r.Errors = append(r.Errors, fmt.Sprintf("Switch mới: thiếu dòng cho member %d (model %s có %d member)", i, modelName, len(members)))
			}
		}
		if len(r.Errors) > 0 {
			return nil
		}
		return im.apply(&r, ImportCreate, func() error {
			imp := newPlaceImpact()
			if err := createSwitch(im.ctx, im.tx, im.actor, SwitchCreate{Name: first.get(hName), ClusterID: clusterID, ModelID: modelID, Members: members}, &imp); err != nil {
				return err
			}
			if len(imp.Blocks) > 0 {
				return ruleErr("%s", strings.Join(imp.Blocks, "; "))
			}
			r.Changes = []string{"Model " + modelName, "Vị trí: " + imp.To}
			if clusterName != "" {
				r.Changes = append(r.Changes, "Cụm: "+clusterName)
			}
			return nil
		})
	}

	r.Key = strings.Replace(r.Key, first.get(hName), cur.name, 1)
	if len(r.Errors) > 0 {
		return nil
	}
	setCluster := clusterCell != "" && (clusterID == nil) != !cur.clusterID.Valid ||
		clusterID != nil && *clusterID != cur.clusterID.Int64
	setModel := modelCell != "" && modelID != cur.modelID
	detail, err := GetSwitch(im.ctx, im.tx, cur.id)
	if err != nil {
		return err
	}
	members := append([]Placement(nil), detail.Members...)
	moved := false
	for _, x := range g {
		if x.member < 0 || x.member >= len(members) {
			r.Errors = append(r.Errors, fmt.Sprintf("Switch có %d member (0–%d), không có member %d", len(members), len(members)-1, x.member))
			continue
		}
		if x.place != nil && *x.place != members[x.member] {
			members[x.member], moved = *x.place, true
		}
	}
	if len(r.Errors) > 0 {
		return nil
	}
	if !setCluster && !setModel && !moved {
		r.Action = ImportUnchanged
		return nil
	}
	return im.apply(&r, ImportUpdate, func() error {
		var changes []string
		bulk := func(req SwitchBulkRequest) error {
			req.IDs = []int64{cur.id}
			imp, err := applySwitchBulk(im.ctx, im.tx, im.actor, req)
			if err != nil {
				return err
			}
			if len(imp.Blocks) > 0 {
				return ruleErr("%s", strings.Join(imp.Blocks, "; "))
			}
			if imp.IPsFlagged > 0 {
				changes = append(changes, fmt.Sprintf("%d IP gắn cờ cảnh báo (server không còn cắm đúng cụm)", imp.IPsFlagged))
			}
			return nil
		}
		if setCluster {
			to := clusterName
			changes = append(changes, change("Cụm", cur.cluster.String, to))
			if err := bulk(SwitchBulkRequest{SetCluster: true, ClusterID: clusterID}); err != nil {
				return err
			}
		}
		if setModel {
			changes = append(changes, change("Model", cur.model, modelName))
			if err := bulk(SwitchBulkRequest{SetModel: true, ModelID: modelID}); err != nil {
				return err
			}
		}
		if moved {
			imp := newPlaceImpact()
			if err := updateSwitch(im.ctx, im.tx, im.actor, cur.id, SwitchEdit{Name: cur.name, Members: members}, &imp); err != nil {
				return err
			}
			if len(imp.Blocks) > 0 {
				return ruleErr("%s", strings.Join(imp.Blocks, "; "))
			}
			changes = append(changes, change("Vị trí", imp.From, imp.To))
		}
		r.Changes = changes
		return nil
	})
}

// ---------- Lỗ switch ----------

var holeRe = regexp.MustCompile(`(?i)^(?:[a-z]{2}-)?(\d+)/0/(\d+)$`)

// ParseHole đọc tên lỗ "{member}/0/{n}", nhận cả tiền tố ge-/xe-/et-.
func ParseHole(s string) (member, port int, ok bool) {
	m := holeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	member, _ = strconv.Atoi(m[1])
	port, _ = strconv.Atoi(m[2])
	return member, port, true
}

type holeRef struct {
	portID, switchID int64
	switchName       string
	member, port     int
	unusable         bool
	reason           string
}

// findHole tìm lỗ theo tên switch và tên lỗ. Lời báo khác rỗng = không tìm thấy.
func (im *importer) findHole(switchName, hole string) (holeRef, string, error) {
	h := holeRef{}
	member, port, ok := ParseHole(hole)
	if !ok {
		return h, fmt.Sprintf("Lỗ %q không hợp lệ (ví dụ 0/0/12 hoặc xe-0/0/12)", hole), nil
	}
	err := im.tx.QueryRowContext(im.ctx, `
SELECT p.id, sw.id, sw.name, m.member_no, p.port_no, p.unusable, coalesce(p.unusable_reason, '')
  FROM switch_ports p JOIN switch_members m ON m.id = p.member_id JOIN switches sw ON sw.id = m.switch_id
 WHERE lower(sw.name) = lower(?) AND m.member_no = ? AND p.port_no = ?`, switchName, member, port).
		Scan(&h.portID, &h.switchID, &h.switchName, &h.member, &h.port, &h.unusable, &h.reason)
	if errors.Is(err, sql.ErrNoRows) {
		var n int
		if err := im.tx.QueryRowContext(im.ctx, `SELECT count(*) FROM switches WHERE lower(name) = lower(?)`, switchName).Scan(&n); err != nil {
			return h, "", err
		}
		if n == 0 {
			return h, fmt.Sprintf("Switch %q chưa có", switchName), nil
		}
		return h, fmt.Sprintf("Switch %s không có lỗ %s", switchName, SwitchPortName(member, port)), nil
	}
	return h, "", err
}

func (im *importer) sheetSwitchPorts(rows []SheetRow) error {
	return im.keyedRows(SheetSwitchPort, rows, func(in SheetRow) (string, string, string) {
		sw, hole := in.get(hSwitch), in.get(hHole)
		if sw == "" || hole == "" {
			return sw + " " + hole, "", "Cần cả Switch và Lỗ"
		}
		m, p, ok := ParseHole(hole)
		if !ok {
			return sw + " " + hole, "", fmt.Sprintf("Lỗ %q không hợp lệ (ví dụ 0/0/12 hoặc xe-0/0/12)", hole)
		}
		return sw + " " + SwitchPortName(m, p), lowerKey(sw, SwitchPortName(m, p)), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		h, msg, err := im.findHole(in.get(hSwitch), in.get(hHole))
		if err != nil {
			return err
		}
		if msg != "" {
			r.Errors = append(r.Errors, msg)
			return nil
		}
		r.Key = h.switchName + " " + SwitchPortName(h.member, h.port)
		var errs []string
		if in.get(hUnusable) == "" {
			errs = append(errs, "Thiếu cột Không dùng (Có / Không)")
		}
		unusable := boolCell(hUnusable, in.get(hUnusable), h.unusable, &errs)
		reason, _ := textField(in.get(hReason), h.reason)
		if !unusable {
			reason = ""
		}
		if r.Errors = errs; len(errs) > 0 {
			return nil
		}
		var d diffList
		d.add("Không dùng", yesNo(h.unusable), yesNo(unusable))
		d.add("Lý do", h.reason, reason)
		if len(d) == 0 {
			r.Action = ImportUnchanged
			return nil
		}
		r.Changes = d
		return im.apply(r, ImportUpdate, func() error {
			return setPortUnusable(im.ctx, im.tx, im.actor, h.switchID, h.portID, PortUnusableRequest{Unusable: unusable, Reason: reason})
		})
	})
}

// ---------- Đấu nối ----------

type cablePlan struct {
	r                ImportRowResult
	serverID, portID int64
	portName, speed  string
	cur              *holeRef // dây đang cắm
	target           *holeRef // lỗ đích (nil = không cắm)
	remove           bool     // rút dây đang cắm (rút hẳn hoặc chuyển)
}

func (im *importer) sheetCables(rows []SheetRow) error {
	var plans []*cablePlan
	seen := map[string]int{}
	for _, in := range rows {
		p := &cablePlan{r: ImportRowResult{Sheet: SheetCable, Row: in.Row, Key: in.get(hSerial) + " " + in.get(hServerPort)}}
		plans = append(plans, p)
		if err := im.planCable(in, p, seen); err != nil {
			return err
		}
	}
	// Lượt 1: rút dây cũ (để dòng sau cắm được vào lỗ vừa trống). Lượt 2: cắm dây mới.
	for _, p := range plans {
		if !p.remove || len(p.r.Errors) > 0 {
			continue
		}
		if err := im.apply(&p.r, ImportUpdate, func() error { return disconnect(im.ctx, im.tx, im.actor, p.serverID, p.portID) }); err != nil {
			return err
		}
	}
	for _, p := range plans {
		if p.target == nil || len(p.r.Errors) > 0 {
			continue
		}
		action := ImportCreate
		if p.cur != nil {
			action = ImportUpdate
		}
		if err := im.apply(&p.r, action, func() error {
			return connect(im.ctx, im.tx, im.actor, p.serverID, ConnectRequest{ModelPortID: p.portID, SwitchPortID: p.target.portID})
		}); err != nil {
			return err
		}
	}
	for _, p := range plans {
		im.add(p.r)
	}
	return nil
}

func (im *importer) planCable(in SheetRow, p *cablePlan, seen map[string]int) error {
	r := &p.r
	serial, port := in.get(hSerial), in.get(hServerPort)
	if serial == "" || port == "" {
		r.Errors = append(r.Errors, "Cần cả Serial và Port server")
		return nil
	}
	var modelID int64
	var realSerial string
	err := im.tx.QueryRowContext(im.ctx, `SELECT id, serial, model_id FROM servers WHERE lower(serial) = lower(?)`, serial).Scan(&p.serverID, &realSerial, &modelID)
	if errors.Is(err, sql.ErrNoRows) {
		r.Errors = append(r.Errors, fmt.Sprintf("Server %q không có trong hệ thống", serial))
		return nil
	}
	if err != nil {
		return err
	}
	err = im.tx.QueryRowContext(im.ctx, `SELECT id, name, speed FROM server_model_ports WHERE model_id = ? AND lower(name) = lower(?)`, modelID, port).
		Scan(&p.portID, &p.portName, &p.speed)
	if errors.Is(err, sql.ErrNoRows) {
		r.Errors = append(r.Errors, fmt.Sprintf("Model của server %s không có port %q (xem sheet %s)", realSerial, port, SheetModelPort))
		return nil
	}
	if err != nil {
		return err
	}
	r.Key = realSerial + " " + p.portName
	k := fmt.Sprintf("%d/%d", p.serverID, p.portID)
	if first, dup := seen[k]; dup {
		r.Errors = append(r.Errors, fmt.Sprintf("Trùng với dòng %d", first))
		return nil
	}
	seen[k] = in.Row

	var cur holeRef
	err = im.tx.QueryRowContext(im.ctx, `
SELECT p.id, sw.id, sw.name, m.member_no, p.port_no FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id JOIN switch_members m ON m.id = p.member_id JOIN switches sw ON sw.id = m.switch_id
 WHERE c.server_id = ? AND c.model_port_id = ?`, p.serverID, p.portID).Scan(&cur.portID, &cur.switchID, &cur.switchName, &cur.member, &cur.port)
	switch {
	case err == nil:
		p.cur = &cur
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	where := func(h *holeRef) string { return h.switchName + " " + DisplayPort(h.member, h.port, p.speed) }

	sw, hole := in.get(hSwitch), in.get(hHole)
	clear := (sw == ClearMark || hole == ClearMark) && (sw == "" || sw == ClearMark) && (hole == "" || hole == ClearMark)
	switch {
	case sw == "" && hole == "":
		r.Action = ImportUnchanged
	case clear:
		if p.cur == nil {
			r.Action = ImportUnchanged
			return nil
		}
		p.remove = true
		r.Changes = []string{"Rút dây khỏi " + where(p.cur)}
	case sw == "" || hole == "":
		r.Errors = append(r.Errors, "Cần cả Switch và Lỗ (\"-\" ở cả hai = rút dây)")
	default:
		h, msg, err := im.findHole(sw, hole)
		if err != nil {
			return err
		}
		if msg != "" {
			r.Errors = append(r.Errors, msg)
			return nil
		}
		if p.cur != nil && p.cur.portID == h.portID {
			r.Action = ImportUnchanged
			return nil
		}
		p.target = &h
		if p.cur != nil {
			p.remove = true
			r.Changes = []string{"Chuyển dây: " + where(p.cur) + " → " + where(&h)}
		} else {
			r.Changes = []string{"Cắm vào " + where(&h)}
		}
	}
	return nil
}

// ---------- IP ----------

type ipRangeRef struct {
	id     int64
	prefix netip.Prefix
	link   string
}

func (im *importer) sheetIPs(rows []SheetRow) error {
	var ranges []ipRangeRef
	rs, err := im.tx.QueryContext(im.ctx, `SELECT id, cidr, link FROM ip_ranges`)
	if err != nil {
		return err
	}
	for rs.Next() {
		var x ipRangeRef
		var cidr string
		if err := rs.Scan(&x.id, &cidr, &x.link); err != nil {
			rs.Close()
			return err
		}
		if p, err := netip.ParsePrefix(cidr); err == nil {
			x.prefix = p.Masked()
			ranges = append(ranges, x)
		}
	}
	if err := closeRows(rs); err != nil {
		return err
	}
	// Subnet nhỏ nhất trước: tự chọn subnet chứa IP lấy được dải sâu nhất.
	sort.Slice(ranges, func(a, b int) bool { return ranges[a].prefix.Bits() > ranges[b].prefix.Bits() })

	return im.keyedRows(SheetIP, rows, func(in SheetRow) (string, string, string) {
		a, ok := ParseIPv4(in.get(hIP))
		if !ok {
			return in.get(hIP), "", fmt.Sprintf("IP không hợp lệ: %q", in.get(hIP))
		}
		return a.String(), a.String(), ""
	}, func(in SheetRow, r *ImportRowResult) error {
		addr, _ := ParseIPv4(in.get(hIP))
		var subnet *netip.Prefix
		if s := in.get(hSubnet); s != "" && s != ClearMark {
			p, err := netip.ParsePrefix(s)
			if err != nil || !p.Addr().Is4() {
				r.Errors = append(r.Errors, fmt.Sprintf("Subnet không hợp lệ: %q", s))
				return nil
			}
			p = p.Masked()
			subnet = &p
		}
		var (
			id       int64
			rangeID  int64
			cidr     string
			serverID sql.NullInt64
			serial   sql.NullString
			cur      IPSave
			mac      sql.NullString
			owner    sql.NullString
			host     sql.NullString
			note     sql.NullString
		)
		err := im.tx.QueryRowContext(im.ctx, `
SELECT i.id, i.range_id, r.cidr, i.server_id, s.serial, i.status, i.mac, i.owner, i.hostname, i.note
  FROM ips i JOIN ip_ranges r ON r.id = i.range_id LEFT JOIN servers s ON s.id = i.server_id WHERE i.address = ?`, addr.String()).
			Scan(&id, &rangeID, &cidr, &serverID, &serial, &cur.Status, &mac, &owner, &host, &note)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		cur.MAC, cur.Owner, cur.Hostname, cur.Note = mac.String, owner.String, host.String, note.String
		next := cur
		next.Status, _ = textField(in.get(hStatus), cur.Status)
		next.MAC, _ = textField(in.get(hMAC), cur.MAC)
		next.Owner, _ = textField(in.get(hOwner), cur.Owner)
		next.Hostname, _ = textField(in.get(hHostname), cur.Hostname)
		next.Note, _ = textField(in.get(hNote), cur.Note)
		serialCell := in.get(hSerial)

		if exists {
			if subnet != nil && subnet.String() != cidr {
				r.Errors = append(r.Errors, fmt.Sprintf("IP thuộc subnet %s, không đổi subnet qua import", cidr))
			}
			switch {
			case serialCell == "":
			case serverID.Valid && !strings.EqualFold(serialCell, serial.String):
				r.Errors = append(r.Errors, fmt.Sprintf("IP đang cấp cho server %s: không đổi server của IP qua import (gỡ IP ở trang server trước)", serial.String))
			case !serverID.Valid && serialCell != ClearMark:
				r.Errors = append(r.Errors, "IP đang không gắn server: muốn cấp cho server thì xóa IP ở subnet rồi nhập lại")
			}
			norm := next
			if err := norm.normalize(serverID.Valid); err != nil {
				if msg, ok := ruleMsg(err); ok {
					r.Errors = append(r.Errors, msg)
				} else {
					return err
				}
			}
			if len(r.Errors) > 0 {
				return nil
			}
			var d diffList
			d.add("Trạng thái", cur.Status, norm.Status)
			d.add("MAC", cur.MAC, norm.MAC)
			d.add("Người phụ trách", cur.Owner, norm.Owner)
			d.add("Hostname", cur.Hostname, norm.Hostname)
			d.add("Ghi chú", cur.Note, norm.Note)
			if len(d) == 0 {
				r.Action = ImportUnchanged
				return nil
			}
			r.Changes = d
			return im.apply(r, ImportUpdate, func() error { return updateIP(im.ctx, im.tx, im.actor, id, next) })
		}

		// IP mới: chọn subnet.
		var rg *ipRangeRef
		for i := range ranges {
			x := &ranges[i]
			if subnet != nil {
				if x.prefix == *subnet {
					rg = x
				}
				continue
			}
			if x.prefix.Contains(addr) && (x.link == "Cluster" || x.link == "Anycast") {
				rg = x
				break
			}
		}
		switch {
		case rg == nil && subnet != nil:
			r.Errors = append(r.Errors, fmt.Sprintf("Subnet %s chưa có", subnet))
		case rg == nil:
			r.Errors = append(r.Errors, fmt.Sprintf("Không có subnet nào (gắn cụm switch hoặc Anycast) chứa %s", addr))
		}
		if len(r.Errors) > 0 {
			return nil
		}
		next.Address = addr.String()
		if serialCell == "" || serialCell == ClearMark {
			r.Changes = []string{fmt.Sprintf("IP không gắn server, subnet %s", rg.prefix)}
			return im.apply(r, ImportCreate, func() error {
				_, err := createIP(im.ctx, im.tx, im.actor, rg.id, next)
				return err
			})
		}
		var sid int64
		var realSerial string
		err = im.tx.QueryRowContext(im.ctx, `SELECT id, serial FROM servers WHERE lower(serial) = lower(?)`, serialCell).Scan(&sid, &realSerial)
		if errors.Is(err, sql.ErrNoRows) {
			r.Errors = append(r.Errors, fmt.Sprintf("Server %q không có trong hệ thống", serialCell))
			return nil
		}
		if err != nil {
			return err
		}
		r.Changes = []string{fmt.Sprintf("Cấp cho server %s, subnet %s", realSerial, rg.prefix)}
		return im.apply(r, ImportCreate, func() error {
			if _, err := assignIPs(im.ctx, im.tx, im.actor, sid, AssignRequest{RangeID: rg.id, Address: addr.String()}); err != nil {
				return err
			}
			if next.Status == "" && next.MAC == "" && next.Owner == "" && next.Hostname == "" && next.Note == "" {
				return nil
			}
			var newID int64
			if err := im.tx.QueryRowContext(im.ctx, `SELECT id FROM ips WHERE address = ?`, addr.String()).Scan(&newID); err != nil {
				return err
			}
			return updateIP(im.ctx, im.tx, im.actor, newID, next)
		})
	})
}
