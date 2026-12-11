package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// ---------- Model server ----------

// ModelPort là một port của model server.
type ModelPort struct {
	ID    int64  `json:"id"` // 0 = port mới (khi gửi lên)
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // Data | Mgmt
	Speed string `json:"speed"` // 25G, 1G...
	// PortType là loại port (quang, đồng...), chọn trong các loại khai báo ở model switch. nil = chưa chọn.
	PortType *string `json:"portType"`
	// Color là màu dây của port khi vẽ ở Rack view ("#rrggbb"). nil = màu mặc định theo loại Data/Mgmt.
	Color  *string `json:"color"`
	Cables int     `json:"cables"`
}

// ServerModelRow là một model server trong màn Settings.
type ServerModelRow struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Color       *string     `json:"color"` // màu server ở Rack view; nil = mặc định
	UHeight     int         `json:"uHeight"`
	PSUCount    *int        `json:"psuCount"`
	PSUWatt     *float64    `json:"psuWatt"`
	LoadFactor  *float64    `json:"loadFactor"` // 0.35 = 35%
	PowerW      *float64    `json:"powerW"`
	ServerCount int         `json:"serverCount"`
	ActiveCount int         `json:"activeCount"` // đang lắp trong rack (không tính thu hồi)
	Ports       []ModelPort `json:"ports"`
}

// ListServerModels trả về mọi model server kèm port và số server đang dùng.
func ListServerModels(ctx context.Context, q Querier) ([]ServerModelRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT m.id, m.name, m.description, m.color, m.u_height, m.psu_count, m.psu_watt, m.load_factor,
       (SELECT count(*) FROM servers s WHERE s.model_id = m.id),
       (SELECT count(*) FROM servers s WHERE s.model_id = m.id AND s.rack_id IS NOT NULL
           AND coalesce(s.manual_status, '') <> 'Thu hồi')
  FROM server_models m ORDER BY m.name`)
	if err != nil {
		return nil, err
	}
	out := []ServerModelRow{}
	idx := map[int64]int{}
	for rows.Next() {
		var m ServerModelRow
		if err := rows.Scan(&m.ID, &m.Name, &m.Description, &m.Color, &m.UHeight, &m.PSUCount, &m.PSUWatt, &m.LoadFactor,
			&m.ServerCount, &m.ActiveCount); err != nil {
			rows.Close()
			return nil, err
		}
		if w, ok := (PowerSpec{m.PSUCount, m.PSUWatt, m.LoadFactor}).ServerPowerW(); ok {
			m.PowerW = &w
		}
		m.Ports = []ModelPort{}
		idx[m.ID] = len(out)
		out = append(out, m)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `
SELECT p.model_id, p.id, p.name, p.kind, p.speed, p.port_type, p.color,
       (SELECT count(*) FROM connections c WHERE c.model_port_id = p.id)
  FROM server_model_ports p
 ORDER BY p.model_id, p.kind = 'Mgmt', length(p.name), p.name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var mid int64
		var p ModelPort
		if err := rows.Scan(&mid, &p.ID, &p.Name, &p.Kind, &p.Speed, &p.PortType, &p.Color, &p.Cables); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[mid]; ok {
			out[i].Ports = append(out[i].Ports, p)
		}
	}
	return out, closeRows(rows)
}

// ServerModelUpdate là dữ liệu sửa model server. Ports là danh sách port mới đầy đủ:
// port có ID giữ nguyên dây đang cắm; port cũ không còn trong danh sách sẽ bị xóa (gỡ dây).
type ServerModelUpdate struct {
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Color       *string     `json:"color"`
	UHeight     int         `json:"uHeight"`
	PSUCount    *int        `json:"psuCount"`
	PSUWatt     *float64    `json:"psuWatt"`
	LoadFactor  *float64    `json:"loadFactor"`
	Ports       []ModelPort `json:"ports"`
}

// RackPowerChange là một rack vượt ngưỡng sau khi sửa model.
type RackPowerChange struct {
	Rack    string  `json:"rack"` // "L03_01.F12"
	BeforeW float64 `json:"beforeW"`
	AfterW  float64 `json:"afterW"`
	LimitW  float64 `json:"limitW"`
	WasOver bool    `json:"wasOver"`
}

// ModelImpact là tác động của việc sửa model (quy tắc 8, 9). Blocks khác rỗng → không được lưu.
type ModelImpact struct {
	Servers       int               `json:"servers"`       // số server dùng model (kể cả thu hồi)
	ActiveServers int               `json:"activeServers"` // số server đang lắp
	Switches      int               `json:"switches"`      // model switch: số switch dùng model
	RemovedPorts  []string          `json:"removedPorts"`  // tên port bị xóa
	AddedPorts    []string          `json:"addedPorts"`
	CablesRemoved int               `json:"cablesRemoved"` // số dây sẽ bị gỡ
	PowerBeforeW  *float64          `json:"powerBeforeW"`  // công suất 1 server trước / sau
	PowerAfterW   *float64          `json:"powerAfterW"`
	RacksOver     []RackPowerChange `json:"racksOver"` // rack vượt ngưỡng sau khi sửa
	Blocks        []string          `json:"blocks"`    // lý do chặn
	Changed       bool              `json:"changed"`   // có thay đổi gì không
}

var speedRe = regexp.MustCompile(`^\d+(\.\d+)?G$`)

const (
	maxModelU     = 60
	maxPSU        = 16
	maxPSUWatt    = 10000
	maxModelPorts = 64
)

func validateServerModel(req *ServerModelUpdate) error {
	name, err := cleanName(req.Name, "model")
	if err != nil {
		return err
	}
	req.Name = name
	if req.Description, err = optText(req.Description, "Mô tả", maxDescriptionLen); err != nil {
		return err
	}
	if req.Color, err = optColor(req.Color); err != nil {
		return err
	}
	if req.UHeight < 1 || req.UHeight > maxModelU {
		return ruleErr("Số U phải từ 1 đến %d", maxModelU)
	}
	if req.PSUCount != nil && (*req.PSUCount < 0 || *req.PSUCount > maxPSU) {
		return ruleErr("Số PSU phải từ 0 đến %d", maxPSU)
	}
	if req.PSUWatt != nil && (math.IsNaN(*req.PSUWatt) || *req.PSUWatt < 0 || *req.PSUWatt > maxPSUWatt) {
		return ruleErr("Công suất PSU phải từ 0 đến %d W", maxPSUWatt)
	}
	if req.LoadFactor != nil && (math.IsNaN(*req.LoadFactor) || *req.LoadFactor < 0 || *req.LoadFactor > 1) {
		return ruleErr("Hệ số tải phải từ 0 đến 100%%")
	}
	if len(req.Ports) > maxModelPorts {
		return ruleErr("Tối đa %d port", maxModelPorts)
	}
	seen := map[string]bool{}
	mgmt := 0
	for i := range req.Ports {
		p := &req.Ports[i]
		p.Name = strings.TrimSpace(p.Name)
		p.Speed = strings.ToUpper(strings.TrimSpace(p.Speed))
		if p.Name == "" {
			return ruleErr("Tên port không được để trống")
		}
		key := strings.ToLower(p.Name)
		if seen[key] {
			return ruleErr("Trùng tên port %q", p.Name)
		}
		seen[key] = true
		if p.Kind != "Data" && p.Kind != "Mgmt" {
			return ruleErr("Loại port %q phải là Data hoặc Mgmt", p.Name)
		}
		if p.Kind == "Mgmt" {
			mgmt++
		}
		if !speedRe.MatchString(p.Speed) {
			return ruleErr("Tốc độ port %q không hợp lệ (ví dụ 1G, 10G, 25G)", p.Name)
		}
		if p.PortType, err = optText(p.PortType, "Loại port", maxPortTypeLen); err != nil {
			return err
		}
		if p.Color, err = optColor(p.Color); err != nil {
			return ruleErr("Port %q: %v", p.Name, err)
		}
	}
	if mgmt > 1 {
		return ruleErr("Model chỉ có tối đa 1 port Mgmt")
	}
	return nil
}

// PreviewServerModel tính tác động của việc sửa model server mà không ghi gì.
func PreviewServerModel(ctx context.Context, d *db.DB, id int64, req ServerModelUpdate) (ModelImpact, error) {
	if err := validateServerModel(&req); err != nil {
		return ModelImpact{}, err
	}
	tx, err := d.W.BeginTx(ctx, nil) // đọc trên kết nối ghi để thấy đúng dữ liệu sẽ sửa
	if err != nil {
		return ModelImpact{}, err
	}
	defer tx.Rollback()
	imp, _, err := serverModelImpact(ctx, tx, id, req)
	return imp, err
}

type serverModelOld struct {
	name                string
	description         *string
	color               *string
	uHeight             int
	psuCount            *int
	psuWatt, loadFactor *float64
	ports               map[int64]ModelPort
}

func serverModelImpact(ctx context.Context, tx *sql.Tx, id int64, req ServerModelUpdate) (ModelImpact, serverModelOld, error) {
	imp := ModelImpact{RemovedPorts: []string{}, AddedPorts: []string{}, RacksOver: []RackPowerChange{}, Blocks: []string{}}
	var old serverModelOld
	err := tx.QueryRowContext(ctx,
		`SELECT name, description, color, u_height, psu_count, psu_watt, load_factor FROM server_models WHERE id = ?`, id).
		Scan(&old.name, &old.description, &old.color, &old.uHeight, &old.psuCount, &old.psuWatt, &old.loadFactor)
	if errors.Is(err, sql.ErrNoRows) {
		return imp, old, ErrNotFound
	}
	if err != nil {
		return imp, old, err
	}

	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM server_models WHERE name = ? AND id <> ?`, req.Name, id).Scan(&dup); err != nil {
		return imp, old, err
	}
	if dup > 0 {
		return imp, old, ruleErr("Đã có model tên %q", req.Name)
	}

	// Port cũ và số dây đang cắm.
	old.ports = map[int64]ModelPort{}
	rows, err := tx.QueryContext(ctx, `
SELECT p.id, p.name, p.kind, p.speed, p.port_type, p.color, (SELECT count(*) FROM connections c WHERE c.model_port_id = p.id)
  FROM server_model_ports p WHERE p.model_id = ?`, id)
	if err != nil {
		return imp, old, err
	}
	for rows.Next() {
		var p ModelPort
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.Speed, &p.PortType, &p.Color, &p.Cables); err != nil {
			rows.Close()
			return imp, old, err
		}
		old.ports[p.ID] = p
	}
	if err := closeRows(rows); err != nil {
		return imp, old, err
	}
	if err := checkPortTypes(ctx, tx, req.Ports, old.ports); err != nil {
		return imp, old, err
	}

	kept := map[int64]bool{}
	for _, p := range req.Ports {
		if p.ID == 0 {
			imp.AddedPorts = append(imp.AddedPorts, p.Name)
			continue
		}
		o, ok := old.ports[p.ID]
		if !ok {
			return imp, old, ruleErr("Port %q không thuộc model này", p.Name)
		}
		kept[p.ID] = true
		if o.Name != p.Name || o.Kind != p.Kind || o.Speed != p.Speed || !eqStrPtr(o.PortType, p.PortType) || !eqStrPtr(o.Color, p.Color) {
			imp.Changed = true
		}
	}
	for pid, p := range old.ports {
		if !kept[pid] {
			imp.RemovedPorts = append(imp.RemovedPorts, p.Name)
			imp.CablesRemoved += p.Cables
		}
	}
	sort.Strings(imp.RemovedPorts)
	if len(imp.AddedPorts) > 0 || len(imp.RemovedPorts) > 0 {
		imp.Changed = true
	}

	if err := tx.QueryRowContext(ctx, `
SELECT count(*), coalesce(sum(rack_id IS NOT NULL AND coalesce(manual_status, '') <> 'Thu hồi'), 0)
  FROM servers WHERE model_id = ?`, id).Scan(&imp.Servers, &imp.ActiveServers); err != nil {
		return imp, old, err
	}

	// Công suất (quy tắc 11): rack nào vượt ngưỡng sau khi sửa.
	before, okB := PowerSpec{old.psuCount, old.psuWatt, old.loadFactor}.ServerPowerW()
	after, okA := PowerSpec{req.PSUCount, req.PSUWatt, req.LoadFactor}.ServerPowerW()
	if okB {
		imp.PowerBeforeW = &before
	}
	if okA {
		imp.PowerAfterW = &after
	}
	if req.Name != old.name || !eqStrPtr(req.Description, old.description) || !eqStrPtr(req.Color, old.color) ||
		req.UHeight != old.uHeight || okA != okB || before != after ||
		!eqIntPtr(old.psuCount, req.PSUCount) || !eqFloatPtr(old.psuWatt, req.PSUWatt) || !eqFloatPtr(old.loadFactor, req.LoadFactor) {
		imp.Changed = true
	}
	if okA != okB || before != after {
		racks, err := ListRacks(ctx, tx)
		if err != nil {
			return imp, old, err
		}
		perRack, err := activeCountByRack(ctx, tx, id)
		if err != nil {
			return imp, old, err
		}
		for _, r := range racks {
			n := perRack[r.ID]
			if n == 0 {
				continue
			}
			w := r.PowerW
			if okB {
				w -= float64(n) * before
			}
			if okA {
				w += float64(n) * after
			}
			w = math.Round(w*10) / 10
			if OverLimit(w, r.PowerLimitW) {
				imp.RacksOver = append(imp.RacksOver, RackPowerChange{
					Rack: r.Room + "." + r.Code, BeforeW: r.PowerW, AfterW: w, LimitW: r.PowerLimitW, WasOver: r.Over,
				})
			}
		}
	}

	// Đổi số U: không được chồng U hay vượt khỏi rack (quy tắc 10).
	if req.UHeight != old.uHeight {
		items, err := loadUnitItems(ctx, tx)
		if err != nil {
			return imp, old, err
		}
		imp.Blocks = append(imp.Blocks, UnitConflicts(items, func(it UnitItem) bool {
			return it.Kind == "server" && it.ModelID == id
		}, req.UHeight)...)
	}
	return imp, old, nil
}

func activeCountByRack(ctx context.Context, q Querier, modelID int64) (map[int64]int, error) {
	rows, err := q.QueryContext(ctx, `
SELECT rack_id, count(*) FROM servers
 WHERE model_id = ? AND rack_id IS NOT NULL AND coalesce(manual_status, '') <> 'Thu hồi'
 GROUP BY rack_id`, modelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var rid int64
		var n int
		if err := rows.Scan(&rid, &n); err != nil {
			return nil, err
		}
		out[rid] = n
	}
	return out, rows.Err()
}

// UpdateServerModel sửa model server, áp dụng cho mọi server dùng model (quy tắc 8).
// Port bị xóa: gỡ dây như rút dây — IP giữ lại và gắn cờ cảnh báo (quy tắc 4).
// Chặn khi đổi số U làm chồng U hoặc vượt khỏi rack (quy tắc 10).
func UpdateServerModel(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req ServerModelUpdate) (imp ModelImpact, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { imp, err = updateServerModel(ctx, tx, actor, id, req); return err })
	return imp, err
}

func updateServerModel(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req ServerModelUpdate) (ModelImpact, error) {
	if err := validateServerModel(&req); err != nil {
		return ModelImpact{}, err
	}
	imp, old, err := serverModelImpact(ctx, tx, id, req)
	if err != nil {
		return imp, err
	}
	if len(imp.Blocks) > 0 {
		return imp, ruleErr("Không lưu được: %s", strings.Join(imp.Blocks, "; "))
	}
	if !imp.Changed {
		return imp, nil
	}

	// 1. Gỡ dây trên các port bị xóa, ghi lịch sử từng server.
	kept := map[int64]bool{}
	for _, p := range req.Ports {
		if p.ID != 0 {
			kept[p.ID] = true
		}
	}
	var removedIDs []int64
	for pid := range old.ports {
		if !kept[pid] {
			removedIDs = append(removedIDs, pid)
		}
	}
	affected := map[int64][]string{} // server → port bị gỡ dây
	for _, pid := range removedIDs {
		rows, err := tx.QueryContext(ctx, `SELECT server_id FROM connections WHERE model_port_id = ?`, pid)
		if err != nil {
			return imp, err
		}
		for rows.Next() {
			var sid int64
			if err := rows.Scan(&sid); err != nil {
				rows.Close()
				return imp, err
			}
			affected[sid] = append(affected[sid], old.ports[pid].Name)
		}
		if err := closeRows(rows); err != nil {
			return imp, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE model_port_id = ?`, pid); err != nil {
			return imp, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM server_model_ports WHERE id = ?`, pid); err != nil {
			return imp, err
		}
	}

	// 2. Sửa port còn giữ, thêm port mới. Đổi tên tạm trước để tránh trùng UNIQUE(model_id, name) khi hoán đổi tên.
	for _, p := range req.Ports {
		if p.ID != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE server_model_ports SET name = '~tmp~' || id WHERE id = ?`, p.ID); err != nil {
				return imp, err
			}
		}
	}
	for _, p := range req.Ports {
		if p.ID != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE server_model_ports SET name = ?, kind = ?, speed = ?, port_type = ?, color = ? WHERE id = ?`,
				p.Name, p.Kind, p.Speed, p.PortType, p.Color, p.ID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO server_model_ports(model_id, name, kind, speed, port_type, color) VALUES (?, ?, ?, ?, ?, ?)`,
				id, p.Name, p.Kind, p.Speed, p.PortType, p.Color)
		}
		if err != nil {
			return imp, err
		}
	}

	// 3. Thông số model.
	if _, err := tx.ExecContext(ctx, `
UPDATE server_models SET name = ?, description = ?, color = ?, u_height = ?, psu_count = ?, psu_watt = ?, load_factor = ? WHERE id = ?`,
		req.Name, req.Description, req.Color, req.UHeight, req.PSUCount, req.PSUWatt, req.LoadFactor, id); err != nil {
		return imp, err
	}

	// 4. Cờ cảnh báo IP và lịch sử cho server bị gỡ dây.
	sids := make([]int64, 0, len(affected))
	for sid := range affected {
		sids = append(sids, sid)
	}
	sort.Slice(sids, func(a, b int) bool { return sids[a] < sids[b] })
	for _, sid := range sids {
		warned, _, err := syncIPWarnings(ctx, tx, sid)
		if err != nil {
			return imp, err
		}
		entry := map[string]any{"model": req.Name, "port bị xóa (gỡ dây)": affected[sid]}
		if len(warned) > 0 {
			entry["IP gắn cờ cảnh báo"] = warned
		}
		sidCopy := sid
		if err := audit.Record(ctx, tx, audit.Entry{
			Actor: actor, ObjectType: "server", ObjectID: &sidCopy, Action: "Gỡ dây do sửa model", New: entry,
		}); err != nil {
			return imp, err
		}
	}

	// 5. Lịch sử của model.
	oldPorts := make([]string, 0, len(old.ports))
	for _, p := range old.ports {
		oldPorts = append(oldPorts, portLabel(p))
	}
	sort.Strings(oldPorts)
	newPorts := make([]string, 0, len(req.Ports))
	for _, p := range req.Ports {
		newPorts = append(newPorts, portLabel(p))
	}
	sort.Strings(newPorts)
	oldSnap := modelSnapshot(old.name, old.uHeight, old.psuCount, old.psuWatt, old.loadFactor, oldPorts)
	newSnap := modelSnapshot(req.Name, req.UHeight, req.PSUCount, req.PSUWatt, req.LoadFactor, newPorts)
	if old.description != nil {
		oldSnap["mô tả"] = *old.description
	}
	if req.Description != nil {
		newSnap["mô tả"] = *req.Description
	}
	if old.color != nil {
		oldSnap["màu"] = *old.color
	}
	if req.Color != nil {
		newSnap["màu"] = *req.Color
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server_model", ObjectID: &id, Action: "Sửa model server",
		Old: oldSnap, New: newSnap,
	}); err != nil {
		return imp, err
	}
	return imp, nil
}

func modelSnapshot(name string, u int, psu *int, watt, factor *float64, ports []string) map[string]any {
	m := map[string]any{"tên": name, "U": u, "port": ports}
	if psu != nil {
		m["PSU"] = *psu
	}
	if watt != nil {
		m["W/PSU"] = *watt
	}
	if factor != nil {
		m["hệ số tải"] = *factor
	}
	return m
}

// portLabel là một port trong lịch sử model: "port0 Data 25G Quang".
func portLabel(p ModelPort) string {
	s := fmt.Sprintf("%s %s %s", p.Name, p.Kind, p.Speed)
	if p.PortType != nil {
		s += " " + *p.PortType
	}
	if p.Color != nil {
		s += " màu " + *p.Color
	}
	return s
}

var colorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// optColor chuẩn hóa màu không bắt buộc: rỗng → nil (màu mặc định), còn lại phải dạng #rrggbb (chữ thường).
func optColor(s *string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := strings.ToLower(strings.TrimSpace(*s))
	if v == "" {
		return nil, nil
	}
	if !colorRe.MatchString(v) {
		return nil, ruleErr("Màu %q không hợp lệ (dạng #rrggbb)", *s)
	}
	return &v, nil
}

const (
	maxPortTypeLen    = 40
	maxDescriptionLen = 500
)

// optText chuẩn hóa ô chữ không bắt buộc: cắt khoảng trắng, rỗng → nil, kiểm độ dài.
func optText(s *string, what string, limit int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > limit {
		return nil, ruleErr("%s dài quá %d ký tự", what, limit)
	}
	return &v, nil
}

// PortTypes trả về các loại port đã khai báo ở model switch (không phân biệt hoa thường khi so trùng).
func PortTypes(ctx context.Context, q Querier) ([]string, error) {
	rows, err := q.QueryContext(ctx, `
SELECT min(port_type) FROM switch_models WHERE port_type IS NOT NULL
 GROUP BY lower(port_type) ORDER BY lower(port_type)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// checkPortTypes: loại port của model server phải là loại đã có ở model switch (không nhập tay).
// Port cũ giữ nguyên loại thì cho qua (loại đó có thể đã bị đổi tên ở model switch).
// Loại được ghi theo đúng cách viết ở model switch.
func checkPortTypes(ctx context.Context, q Querier, ports []ModelPort, old map[int64]ModelPort) error {
	types, err := PortTypes(ctx, q)
	if err != nil {
		return err
	}
	known := make(map[string]string, len(types))
	for _, t := range types {
		known[strings.ToLower(t)] = t
	}
	for i := range ports {
		p := &ports[i]
		if p.PortType == nil {
			continue
		}
		if t, ok := known[strings.ToLower(*p.PortType)]; ok {
			p.PortType = &t
			continue
		}
		if o, ok := old[p.ID]; ok && p.ID != 0 && eqStrPtr(o.PortType, p.PortType) {
			continue
		}
		return ruleErr("Loại port %q của %q chưa có ở model switch nào", *p.PortType, p.Name)
	}
	return nil
}

func eqStrPtr(a, b *string) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func eqIntPtr(a, b *int) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func eqFloatPtr(a, b *float64) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// ---------- Kiểm tra chồng U khi đổi chiều cao ----------

// UnitItem là một thiết bị chiếm U trong rack, dùng để kiểm tra chồng U.
type UnitItem struct {
	Kind    string // server | switch
	ID      int64  // id server hoặc id switch member
	Label   string
	ModelID int64
	RackID  int64
	Rack    string // "L03_01.F12"
	UCount  int
	UStart  int
	UHeight int
}

func loadUnitItems(ctx context.Context, q Querier) ([]UnitItem, error) {
	rows, err := q.QueryContext(ctx, `
SELECT 'server', s.id, s.serial, s.model_id, r.id, rm.code || '.' || r.code, r.u_count, s.u_start, t.u_height
  FROM servers s
  JOIN server_models t ON t.id = s.model_id
  JOIN racks r ON r.id = s.rack_id
  JOIN rooms rm ON rm.id = r.room_id
 WHERE s.u_start IS NOT NULL AND coalesce(s.manual_status, '') <> 'Thu hồi'
UNION ALL
SELECT 'switch', m.id, sw.name, sw.model_id, r.id, rm.code || '.' || r.code, r.u_count, m.u_start, m.u_height
  FROM switch_members m
  JOIN switches sw ON sw.id = m.switch_id
  JOIN racks r ON r.id = m.rack_id
  JOIN rooms rm ON rm.id = r.room_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UnitItem
	for rows.Next() {
		var it UnitItem
		if err := rows.Scan(&it.Kind, &it.ID, &it.Label, &it.ModelID, &it.RackID, &it.Rack, &it.UCount, &it.UStart, &it.UHeight); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// UnitConflicts kiểm tra việc đổi chiều cao của các thiết bị `target` thành newHeight.
// Chỉ báo xung đột MỚI phát sinh (chồng U hoặc vượt nóc rack); xung đột có sẵn từ dữ liệu cũ bỏ qua.
func UnitConflicts(items []UnitItem, target func(UnitItem) bool, newHeight int) []string {
	type span struct{ start, end int } // U đầu, U cuối (tính cả)
	oldSpan := func(it UnitItem) span { return span{it.UStart, it.UStart + max(it.UHeight, 1) - 1} }
	newSpan := func(it UnitItem) span {
		if target(it) {
			return span{it.UStart, it.UStart + newHeight - 1}
		}
		return oldSpan(it)
	}
	overlap := func(a, b span) bool { return a.start <= b.end && b.start <= a.end }
	fmtSpan := func(s span) string {
		if s.start == s.end {
			return fmt.Sprintf("U%d", s.start)
		}
		return fmt.Sprintf("U%d–U%d", s.start, s.end)
	}

	byRack := map[int64][]UnitItem{}
	for _, it := range items {
		byRack[it.RackID] = append(byRack[it.RackID], it)
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, list := range byRack {
		for i, a := range list {
			if !target(a) {
				continue
			}
			na := newSpan(a)
			if na.end > a.UCount && oldSpan(a).end <= a.UCount {
				add(fmt.Sprintf("%s: %s %s vượt quá %dU của rack", a.Rack, a.Label, fmtSpan(na), a.UCount))
			}
			for j, b := range list {
				if i == j {
					continue
				}
				if target(b) && j < i {
					continue // cặp hai thiết bị cùng đổi: chỉ báo một lần
				}
				if overlap(na, newSpan(b)) && !overlap(oldSpan(a), oldSpan(b)) {
					add(fmt.Sprintf("%s: %s %s chồng lên %s %s", a.Rack, a.Label, fmtSpan(na), b.Label, fmtSpan(newSpan(b))))
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// ---------- Model switch ----------

// SwitchModelRow là một model switch trong màn Settings.
type SwitchModelRow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	PortType    *string `json:"portType"` // loại port: quang, đồng... nil = chưa khai báo
	Color       *string `json:"color"`    // màu switch ở Rack view; nil = mặc định
	PortRows    int     `json:"portRows"` // số hàng port khi vẽ mặt switch
	Ports       int     `json:"ports"`
	MemberCount int     `json:"memberCount"`
	UHeight     int     `json:"uHeight"`
	SwitchCount int     `json:"switchCount"`
	PortsUsed   int     `json:"portsUsed"` // số port đang có dây trên mọi switch dùng model
}

// ListSwitchModels trả về mọi model switch kèm số switch đang dùng.
func ListSwitchModels(ctx context.Context, q Querier) ([]SwitchModelRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT m.id, m.name, m.port_type, m.color, m.port_rows, m.ports, m.member_count, m.u_height,
       (SELECT count(*) FROM switches s WHERE s.model_id = m.id),
       (SELECT count(*) FROM connections c
          JOIN switch_ports p ON p.id = c.switch_port_id
          JOIN switch_members mm ON mm.id = p.member_id
          JOIN switches s ON s.id = mm.switch_id
         WHERE s.model_id = m.id)
  FROM switch_models m ORDER BY m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SwitchModelRow{}
	for rows.Next() {
		var m SwitchModelRow
		if err := rows.Scan(&m.ID, &m.Name, &m.PortType, &m.Color, &m.PortRows, &m.Ports, &m.MemberCount, &m.UHeight, &m.SwitchCount, &m.PortsUsed); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SwitchModelUpdate là dữ liệu sửa model switch. Số member không sửa ở đây
// (cần khai báo vị trí member mới trên rack).
type SwitchModelUpdate struct {
	Name     string  `json:"name"`
	PortType *string `json:"portType"` // nhập tay; trùng loại có sẵn (khác hoa thường) thì dùng cách viết có sẵn
	Color    *string `json:"color"`    // "#rrggbb"; nil/rỗng = mặc định
	PortRows int     `json:"portRows"` // 1..8; 0 = mặc định 2
	Ports    int     `json:"ports"`
	UHeight  int     `json:"uHeight"`
}

const maxSwitchPorts = 256

// samePortType: loại port nhập tay trùng loại đã có (không phân biệt hoa thường) → dùng cách viết đã có.
func samePortType(ctx context.Context, q *sql.Tx, t *string, selfID int64) (*string, error) {
	if t == nil {
		return nil, nil
	}
	var existing string
	err := q.QueryRowContext(ctx, `
SELECT port_type FROM switch_models WHERE lower(port_type) = lower(?) AND id <> ? ORDER BY id LIMIT 1`, *t, selfID).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	return &existing, nil
}

func validateSwitchModel(req *SwitchModelUpdate) error {
	name, err := cleanName(req.Name, "model")
	if err != nil {
		return err
	}
	req.Name = name
	if req.PortType, err = optText(req.PortType, "Loại switch", maxPortTypeLen); err != nil {
		return err
	}
	if req.Color, err = optColor(req.Color); err != nil {
		return err
	}
	if req.PortRows == 0 {
		req.PortRows = 2
	}
	if req.PortRows < 1 || req.PortRows > 8 {
		return ruleErr("Số hàng port phải từ 1 đến 8")
	}
	if req.Ports < 1 || req.Ports > maxSwitchPorts {
		return ruleErr("Số port mỗi member phải từ 1 đến %d", maxSwitchPorts)
	}
	if req.UHeight < 1 || req.UHeight > 10 {
		return ruleErr("Số U mỗi member phải từ 1 đến 10")
	}
	return nil
}

type switchModelOld struct {
	name           string
	portType       *string
	color          *string
	portRows       int
	ports, uHeight int
}

func switchModelImpact(ctx context.Context, tx *sql.Tx, id int64, req *SwitchModelUpdate) (ModelImpact, switchModelOld, error) {
	imp := ModelImpact{RemovedPorts: []string{}, AddedPorts: []string{}, RacksOver: []RackPowerChange{}, Blocks: []string{}}
	var old switchModelOld
	err := tx.QueryRowContext(ctx, `SELECT name, port_type, color, port_rows, ports, u_height FROM switch_models WHERE id = ?`, id).
		Scan(&old.name, &old.portType, &old.color, &old.portRows, &old.ports, &old.uHeight)
	if errors.Is(err, sql.ErrNoRows) {
		return imp, old, ErrNotFound
	}
	if err != nil {
		return imp, old, err
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM switch_models WHERE name = ? AND id <> ?`, req.Name, id).Scan(&dup); err != nil {
		return imp, old, err
	}
	if dup > 0 {
		return imp, old, ruleErr("Đã có model tên %q", req.Name)
	}
	if req.PortType, err = samePortType(ctx, tx, req.PortType, id); err != nil {
		return imp, old, err
	}
	imp.Changed = req.Name != old.name || req.Ports != old.ports || req.UHeight != old.uHeight ||
		!eqStrPtr(req.PortType, old.portType) || req.PortRows != old.portRows || !eqStrPtr(req.Color, old.color)
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM switches WHERE model_id = ?`, id).Scan(&imp.Switches); err != nil {
		return imp, old, err
	}

	// Giảm số port: chặn nếu port bị bỏ đang có dây (quy tắc 9).
	rows, err := tx.QueryContext(ctx, `
SELECT sw.name, m.member_no, p.port_no
  FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
 WHERE sw.model_id = ? AND p.port_no >= ?
 ORDER BY sw.name, m.member_no, p.port_no`, id, req.Ports)
	if err != nil {
		return imp, old, err
	}
	var busy []string
	for rows.Next() {
		var name string
		var member, port int
		if err := rows.Scan(&name, &member, &port); err != nil {
			rows.Close()
			return imp, old, err
		}
		busy = append(busy, name+" "+SwitchPortName(member, port))
	}
	if err := closeRows(rows); err != nil {
		return imp, old, err
	}
	if len(busy) > 0 {
		list := busy
		if len(list) > 10 {
			list = append(list[:10:10], fmt.Sprintf("… và %d port khác", len(busy)-10))
		}
		imp.Blocks = append(imp.Blocks, "Các port sau đang có dây, phải gỡ dây trước: "+strings.Join(list, ", "))
	}
	if req.Ports < old.ports {
		imp.RemovedPorts = append(imp.RemovedPorts, fmt.Sprintf("port %d–%d mỗi member", req.Ports, old.ports-1))
	} else if req.Ports > old.ports {
		imp.AddedPorts = append(imp.AddedPorts, fmt.Sprintf("port %d–%d mỗi member", old.ports, req.Ports-1))
	}

	if req.UHeight != old.uHeight {
		items, err := loadUnitItems(ctx, tx)
		if err != nil {
			return imp, old, err
		}
		imp.Blocks = append(imp.Blocks, UnitConflicts(items, func(it UnitItem) bool {
			return it.Kind == "switch" && it.ModelID == id
		}, req.UHeight)...)
	}
	return imp, old, nil
}

// PreviewSwitchModel tính tác động của việc sửa model switch mà không ghi gì.
func PreviewSwitchModel(ctx context.Context, d *db.DB, id int64, req SwitchModelUpdate) (ModelImpact, error) {
	if err := validateSwitchModel(&req); err != nil {
		return ModelImpact{}, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return ModelImpact{}, err
	}
	defer tx.Rollback()
	imp, _, err := switchModelImpact(ctx, tx, id, &req)
	return imp, err
}

// UpdateSwitchModel sửa model switch, áp dụng cho mọi switch dùng model.
// Chặn khi bỏ port đang có dây (quy tắc 9) hoặc đổi số U làm chồng U (quy tắc 10).
func UpdateSwitchModel(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SwitchModelUpdate) (imp ModelImpact, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { imp, err = updateSwitchModel(ctx, tx, actor, id, req); return err })
	return imp, err
}

func updateSwitchModel(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req SwitchModelUpdate) (ModelImpact, error) {
	if err := validateSwitchModel(&req); err != nil {
		return ModelImpact{}, err
	}
	imp, old, err := switchModelImpact(ctx, tx, id, &req)
	if err != nil {
		return imp, err
	}
	if len(imp.Blocks) > 0 {
		return imp, ruleErr("Không lưu được: %s", strings.Join(imp.Blocks, "; "))
	}
	if !imp.Changed {
		return imp, nil
	}

	// Port bị bỏ (đã kiểm không có dây) và port thêm mới cho mọi member.
	if _, err := tx.ExecContext(ctx, `
DELETE FROM switch_ports WHERE port_no >= ? AND member_id IN (
  SELECT m.id FROM switch_members m JOIN switches sw ON sw.id = m.switch_id WHERE sw.model_id = ?)`,
		req.Ports, id); err != nil {
		return imp, err
	}
	if _, err := tx.ExecContext(ctx, `
WITH RECURSIVE n(x) AS (SELECT 0 UNION ALL SELECT x + 1 FROM n WHERE x + 1 < ?)
INSERT INTO switch_ports(member_id, port_no)
SELECT m.id, n.x FROM switch_members m JOIN switches sw ON sw.id = m.switch_id, n
 WHERE sw.model_id = ?
   AND NOT EXISTS (SELECT 1 FROM switch_ports p WHERE p.member_id = m.id AND p.port_no = n.x)`,
		req.Ports, id); err != nil {
		return imp, err
	}
	if req.UHeight != old.uHeight {
		if _, err := tx.ExecContext(ctx, `
UPDATE switch_members SET u_height = ? WHERE switch_id IN (SELECT id FROM switches WHERE model_id = ?)`,
			req.UHeight, id); err != nil {
			return imp, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE switch_models SET name = ?, port_type = ?, color = ?, port_rows = ?, ports = ?, u_height = ? WHERE id = ?`,
		req.Name, req.PortType, req.Color, req.PortRows, req.Ports, req.UHeight, id); err != nil {
		return imp, err
	}
	oldSnap := switchModelSnapshot(old.name, old.portType, old.portRows, old.ports, old.uHeight)
	newSnap := switchModelSnapshot(req.Name, req.PortType, req.PortRows, req.Ports, req.UHeight)
	if old.color != nil {
		oldSnap["màu"] = *old.color
	}
	if req.Color != nil {
		newSnap["màu"] = *req.Color
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch_model", ObjectID: &id, Action: "Sửa model switch",
		Old: oldSnap, New: newSnap,
	}); err != nil {
		return imp, err
	}
	return imp, nil
}

func switchModelSnapshot(name string, portType *string, portRows, ports, u int) map[string]any {
	m := map[string]any{"tên": name, "port mỗi member": ports, "hàng port": portRows, "U": u}
	if portType != nil {
		m["loại"] = *portType
	}
	return m
}
