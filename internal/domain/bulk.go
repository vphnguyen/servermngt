package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// MaxBulk là số đối tượng tối đa trong một lần đổi hàng loạt.
const MaxBulk = 2000

// BulkImpact là tác động của một lần đổi hàng loạt. Blocks khác rỗng → không được lưu.
type BulkImpact struct {
	Selected      int               `json:"selected"`
	Changed       int               `json:"changed"` // số đối tượng thực sự thay đổi
	CablesRemoved int               `json:"cablesRemoved"`
	IPsDeleted    int               `json:"ipsDeleted"`
	IPsFlagged    int               `json:"ipsFlagged"` // IP bị gắn cờ cảnh báo
	IPsCleared    int               `json:"ipsCleared"` // IP được gỡ cờ
	Retired       int               `json:"retired"`
	PortsAdded    int               `json:"portsAdded"`
	PortsRemoved  int               `json:"portsRemoved"`
	RacksOver     []RackPowerChange `json:"racksOver"`
	Blocks        []string          `json:"blocks"`
}

func newBulkImpact(n int) BulkImpact {
	return BulkImpact{Selected: n, RacksOver: []RackPowerChange{}, Blocks: []string{}}
}

func cleanIDs(ids []int64) ([]int64, error) {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, ruleErr("Chưa chọn đối tượng nào")
	}
	if len(out) > MaxBulk {
		return nil, ruleErr("Chỉ đổi tối đa %d đối tượng một lần", MaxBulk)
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out, nil
}

// limitList rút gọn danh sách dài để hiển thị.
func limitList(list []string, n int) string {
	if len(list) <= n {
		return strings.Join(list, "; ")
	}
	return strings.Join(list[:n], "; ") + fmt.Sprintf("; … và %d mục khác", len(list)-n)
}

func rackPowerMap(ctx context.Context, q Querier) (map[int64]RackView, error) {
	racks, err := ListRacks(ctx, q)
	if err != nil {
		return nil, err
	}
	m := make(map[int64]RackView, len(racks))
	for _, r := range racks {
		m[r.ID] = r
	}
	return m, nil
}

// racksNewlyOver: rack vượt ngưỡng sau thay đổi mà công suất có đổi.
func racksNewlyOver(before, after map[int64]RackView) []RackPowerChange {
	out := []RackPowerChange{}
	for id, a := range after {
		b := before[id]
		if a.Over && a.PowerW != b.PowerW {
			out = append(out, RackPowerChange{Rack: a.Room + "." + a.Code, BeforeW: b.PowerW, AfterW: a.PowerW, LimitW: a.PowerLimitW, WasOver: b.Over})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rack < out[j].Rack })
	return out
}

// runBulk chạy apply trong một transaction ghi: preview → luôn rollback; lưu → commit nếu không có lý do chặn.
func runBulk(ctx context.Context, d *db.DB, commit bool, apply func(tx *sql.Tx) (BulkImpact, error)) (BulkImpact, error) {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return BulkImpact{}, err
	}
	defer tx.Rollback()
	imp, err := apply(tx)
	if err != nil {
		return imp, err
	}
	if !commit {
		return imp, nil
	}
	if len(imp.Blocks) > 0 {
		return imp, ruleErr("Không lưu được: %s", limitList(imp.Blocks, 5))
	}
	return imp, tx.Commit()
}

// ---------- Server ----------

// Trạng thái thủ công đặt được khi đổi hàng loạt. "Thu hồi" chạy đủ quy trình quy tắc 7.
const (
	StatusRunning = "Đang chạy"
	StatusRetired = "Thu hồi"
)

// ServerBulkRequest: đổi hàng loạt server. Chỉ trường có Set* = true mới đổi.
// Serial và vị trí (rack, U) không đổi hàng loạt.
type ServerBulkRequest struct {
	IDs           []int64 `json:"ids"`
	SetGroup      bool    `json:"setGroup"`
	Group         string  `json:"group"`
	SetNote       bool    `json:"setNote"`
	Note          string  `json:"note"`
	NoteAppend    bool    `json:"noteAppend"` // true: thêm vào cuối ghi chú cũ
	SetStatus     bool    `json:"setStatus"`
	Status        string  `json:"status"` // "" | Đang chạy | Thu hồi
	SetModel      bool    `json:"setModel"`
	ModelID       int64   `json:"modelId"`
	UnplugData    bool    `json:"unplugData"`
	UnplugMgmt    bool    `json:"unplugMgmt"`
	DeleteDataIPs bool    `json:"deleteDataIps"`
	DeleteMgmtIPs bool    `json:"deleteMgmtIps"`
}

func (r *ServerBulkRequest) validate() error {
	ids, err := cleanIDs(r.IDs)
	if err != nil {
		return err
	}
	r.IDs = ids
	r.Group = strings.TrimSpace(r.Group)
	r.Note = strings.TrimSpace(r.Note)
	if r.SetStatus && r.Status != "" && r.Status != StatusRunning && r.Status != StatusRetired {
		return ruleErr("Trạng thái không hợp lệ: %q", r.Status)
	}
	if r.SetNote && r.NoteAppend && r.Note == "" {
		return ruleErr("Nhập nội dung cần thêm vào ghi chú")
	}
	if !(r.SetGroup || r.SetNote || r.SetStatus || r.SetModel || r.UnplugData || r.UnplugMgmt || r.DeleteDataIPs || r.DeleteMgmtIPs) {
		return ruleErr("Chưa chọn trường hoặc thao tác nào")
	}
	return nil
}

type bulkServer struct {
	id      int64
	serial  string
	modelID int64
	model   string
	rackID  sql.NullInt64
	group   sql.NullString
	note    sql.NullString
	manual  sql.NullString
}

func (s bulkServer) retired() bool { return !s.rackID.Valid || s.manual.String == StatusRetired }

func loadBulkServers(ctx context.Context, tx *sql.Tx, ids []int64) ([]bulkServer, error) {
	out := make([]bulkServer, 0, len(ids))
	for _, id := range ids {
		var s bulkServer
		err := tx.QueryRowContext(ctx, `
SELECT s.id, s.serial, s.model_id, m.name, s.rack_id, s.group_name, s.note, s.manual_status
  FROM servers s JOIN server_models m ON m.id = s.model_id WHERE s.id = ?`, id).
			Scan(&s.id, &s.serial, &s.modelID, &s.model, &s.rackID, &s.group, &s.note, &s.manual)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ruleErr("Server id %d không tồn tại (có thể vừa bị xóa), hãy tải lại trang", id)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// PreviewServerBulk tính tác động của việc đổi hàng loạt server mà không ghi gì.
func PreviewServerBulk(ctx context.Context, d *db.DB, actor audit.Actor, req ServerBulkRequest) (BulkImpact, error) {
	if err := req.validate(); err != nil {
		return BulkImpact{}, err
	}
	return runBulk(ctx, d, false, func(tx *sql.Tx) (BulkImpact, error) { return applyServerBulk(ctx, tx, actor, req) })
}

// ServerBulk đổi hàng loạt server (role Vận hành). Mọi thay đổi ghi lịch sử trên từng server.
func ServerBulk(ctx context.Context, d *db.DB, actor audit.Actor, req ServerBulkRequest) (BulkImpact, error) {
	if err := req.validate(); err != nil {
		return BulkImpact{}, err
	}
	return runBulk(ctx, d, true, func(tx *sql.Tx) (BulkImpact, error) { return applyServerBulk(ctx, tx, actor, req) })
}

func applyServerBulk(ctx context.Context, tx *sql.Tx, actor audit.Actor, req ServerBulkRequest) (BulkImpact, error) {
	imp := newBulkImpact(len(req.IDs))
	servers, err := loadBulkServers(ctx, tx, req.IDs)
	if err != nil {
		return imp, err
	}
	before, err := rackPowerMap(ctx, tx)
	if err != nil {
		return imp, err
	}
	changed := map[int64]bool{}
	record := func(s bulkServer, action string, oldV, newV any) error {
		id := s.id
		changed[id] = true
		return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &id, Action: action, Old: oldV, New: newV})
	}

	// 1. Nhóm, ghi chú, trạng thái (trừ Thu hồi).
	for _, s := range servers {
		oldV, newV := map[string]any{}, map[string]any{}
		group, note, manual := s.group.String, s.note.String, s.manual.String
		if req.SetGroup && group != req.Group {
			oldV["nhóm"], newV["nhóm"] = group, req.Group
			group = req.Group
		}
		if req.SetNote {
			n := req.Note
			if req.NoteAppend && note != "" {
				n = note + "\n" + req.Note
			}
			if n != note {
				oldV["ghi chú"], newV["ghi chú"] = note, n
				note = n
			}
		}
		if req.SetStatus && req.Status != StatusRetired && manual != req.Status {
			if !s.rackID.Valid {
				imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s đã thu hồi (chưa có vị trí): khôi phục phải làm riêng từng server", s.serial))
				continue
			}
			oldV["trạng thái"], newV["trạng thái"] = manual, req.Status
			manual = req.Status
		}
		if len(newV) == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE servers SET group_name = ?, note = ?, manual_status = ? WHERE id = ?`,
			nullStr(group), nullStr(note), nullStr(manual), s.id); err != nil {
			return imp, err
		}
		if err := record(s, "Sửa hàng loạt", oldV, newV); err != nil {
			return imp, err
		}
	}

	// 2. Thu hồi (quy tắc 7): lịch sử IP → xóa IP → gỡ mọi dây → giải phóng U.
	// Chạy trước gỡ dây / xóa IP để tác động không đếm trùng.
	if req.SetStatus && req.Status == StatusRetired {
		for i, s := range servers {
			if !s.rackID.Valid {
				continue // đã thu hồi (không còn vị trí)
			}
			ips, err := serverIPs(ctx, tx, s.id, []string{"Data", "Mgmt"})
			if err != nil {
				return imp, err
			}
			cables, err := serverCables(ctx, tx, s.id, []string{"Data", "Mgmt"})
			if err != nil {
				return imp, err
			}
			var loc string
			_ = tx.QueryRowContext(ctx, `
SELECT rm.code || '.' || r.code || '.U' || coalesce(s.u_start, '?')
  FROM servers s JOIN racks r ON r.id = s.rack_id JOIN rooms rm ON rm.id = r.room_id WHERE s.id = ?`, s.id).Scan(&loc)
			if err := deleteIPs(ctx, tx, ips); err != nil {
				return imp, err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE server_id = ?`, s.id); err != nil {
				return imp, err
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE servers SET rack_id = NULL, u_start = NULL, manual_status = ? WHERE id = ?`, StatusRetired, s.id); err != nil {
				return imp, err
			}
			imp.Retired++
			imp.IPsDeleted += len(ips)
			imp.CablesRemoved += len(cables)
			if err := record(s, "Thu hồi", map[string]any{"vị trí": loc, "IP": ipAddrs(ips), "dây": cableLabels(cables)},
				map[string]any{"trạng thái": StatusRetired}); err != nil {
				return imp, err
			}
			servers[i].rackID = sql.NullInt64{}
		}
	}

	// 3. Gỡ dây theo loại port (quy tắc 4: IP giữ lại, gắn cờ nếu không còn hợp lệ).
	var unplugKinds []string
	if req.UnplugData {
		unplugKinds = append(unplugKinds, "Data")
	}
	if req.UnplugMgmt {
		unplugKinds = append(unplugKinds, "Mgmt")
	}
	if len(unplugKinds) > 0 {
		for _, s := range servers {
			cables, err := serverCables(ctx, tx, s.id, unplugKinds)
			if err != nil {
				return imp, err
			}
			if len(cables) == 0 {
				continue
			}
			for _, c := range cables {
				if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE id = ?`, c.id); err != nil {
					return imp, err
				}
			}
			imp.CablesRemoved += len(cables)
			warned, _, err := syncIPWarnings(ctx, tx, s.id)
			if err != nil {
				return imp, err
			}
			imp.IPsFlagged += len(warned)
			var newV any
			if len(warned) > 0 {
				newV = map[string]any{"IP bị cảnh báo": warned}
			}
			if err := record(s, "Rút dây (hàng loạt)", map[string]any{"dây": cableLabels(cables)}, newV); err != nil {
				return imp, err
			}
		}
	}

	// 4. Xóa IP theo loại range.
	var ipKinds []string
	if req.DeleteDataIPs {
		ipKinds = append(ipKinds, "Data")
	}
	if req.DeleteMgmtIPs {
		ipKinds = append(ipKinds, "Mgmt")
	}
	if len(ipKinds) > 0 {
		for _, s := range servers {
			ips, err := serverIPs(ctx, tx, s.id, ipKinds)
			if err != nil {
				return imp, err
			}
			if len(ips) == 0 {
				continue
			}
			if err := deleteIPs(ctx, tx, ips); err != nil {
				return imp, err
			}
			imp.IPsDeleted += len(ips)
			if err := record(s, "Gỡ IP (hàng loạt)", map[string]any{"IP": ipAddrs(ips)}, nil); err != nil {
				return imp, err
			}
		}
	}

	// 5. Đổi model: dây giữ theo tên + loại port; port không có trong model mới mà còn dây → chặn.
	if req.SetModel {
		if err := bulkChangeModel(ctx, tx, &imp, servers, req.ModelID, record); err != nil {
			return imp, err
		}
	}

	after, err := rackPowerMap(ctx, tx)
	if err != nil {
		return imp, err
	}
	imp.RacksOver = racksNewlyOver(before, after)
	imp.Changed = len(changed)
	sort.Strings(imp.Blocks)
	return imp, nil
}

func bulkChangeModel(ctx context.Context, tx *sql.Tx, imp *BulkImpact, servers []bulkServer, modelID int64,
	record func(bulkServer, string, any, any) error) error {
	var name string
	var uHeight int
	err := tx.QueryRowContext(ctx, `SELECT name, u_height FROM server_models WHERE id = ?`, modelID).Scan(&name, &uHeight)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Model server không tồn tại")
	}
	if err != nil {
		return err
	}
	type port struct {
		id   int64
		kind string
	}
	newPorts := map[string]port{}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, kind FROM server_model_ports WHERE model_id = ?`, modelID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p port
		var n string
		if err := rows.Scan(&p.id, &n, &p.kind); err != nil {
			rows.Close()
			return err
		}
		newPorts[strings.ToLower(n)] = p
	}
	if err := closeRows(rows); err != nil {
		return err
	}

	moving := map[int64]bool{}
	for _, s := range servers {
		if s.modelID != modelID {
			moving[s.id] = true
		}
	}
	if len(moving) == 0 {
		return nil
	}

	// Chồng U / vượt nóc rack với số U của model mới (quy tắc 10).
	items, err := loadUnitItems(ctx, tx)
	if err != nil {
		return err
	}
	imp.Blocks = append(imp.Blocks, UnitConflicts(items, func(it UnitItem) bool {
		return it.Kind == "server" && moving[it.ID]
	}, uHeight)...)

	for _, s := range servers {
		if !moving[s.id] {
			continue
		}
		cables, err := serverCables(ctx, tx, s.id, []string{"Data", "Mgmt"})
		if err != nil {
			return err
		}
		var lost []string
		for _, c := range cables {
			p, ok := newPorts[strings.ToLower(c.port)]
			if !ok || p.kind != c.kind {
				lost = append(lost, c.port)
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE connections SET model_port_id = ? WHERE id = ?`, p.id, c.id); err != nil {
				return err
			}
		}
		if len(lost) > 0 {
			imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s: port %s đang có dây nhưng model %s không có port này (rút dây trước)",
				s.serial, strings.Join(lost, ", "), name))
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE servers SET model_id = ? WHERE id = ?`, modelID, s.id); err != nil {
			return err
		}
		if err := record(s, "Đổi model", map[string]any{"model": s.model}, map[string]any{"model": name}); err != nil {
			return err
		}
	}
	return nil
}

type cableRow struct {
	id          int64
	port, kind  string
	switchName  string
	member, num int
	speed       string
}

func serverCables(ctx context.Context, tx *sql.Tx, serverID int64, kinds []string) ([]cableRow, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT c.id, tp.name, tp.kind, tp.speed, sw.name, m.member_no, p.port_no
  FROM connections c
  JOIN server_model_ports tp ON tp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
 WHERE c.server_id = ?
 ORDER BY tp.kind = 'Mgmt', length(tp.name), tp.name`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	var out []cableRow
	for rows.Next() {
		var c cableRow
		if err := rows.Scan(&c.id, &c.port, &c.kind, &c.speed, &c.switchName, &c.member, &c.num); err != nil {
			return nil, err
		}
		if want[c.kind] {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

func cableLabels(cables []cableRow) []string {
	out := make([]string, 0, len(cables))
	for _, c := range cables {
		out = append(out, fmt.Sprintf("%s → %s %s", c.port, c.switchName, DisplayPort(c.member, c.num, c.speed)))
	}
	return out
}

type ipRow struct {
	id      int64
	address string
}

func serverIPs(ctx context.Context, tx *sql.Tx, serverID int64, kinds []string) ([]ipRow, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT i.id, i.address, r.kind FROM ips i JOIN ip_ranges r ON r.id = i.range_id WHERE i.server_id = ?`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	var out []ipRow
	for rows.Next() {
		var ip ipRow
		var kind string
		if err := rows.Scan(&ip.id, &ip.address, &kind); err != nil {
			return nil, err
		}
		if want[kind] {
			out = append(out, ip)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(a, b int) bool { return addrLessStr(out[a].address, out[b].address) })
	return out, nil
}

func addrLessStr(a, b string) bool {
	pa, okA := ParseIPv4(a)
	pb, okB := ParseIPv4(b)
	if okA && okB {
		return pa.Less(pb)
	}
	return a < b
}

func ipAddrs(ips []ipRow) []string {
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.address)
	}
	return out
}

func deleteIPs(ctx context.Context, tx *sql.Tx, ips []ipRow) error {
	for _, ip := range ips {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ips WHERE id = ?`, ip.id); err != nil {
			return err
		}
	}
	return nil
}

// ---------- Switch ----------

// SwitchBulkRequest: đổi hàng loạt switch (role Quản trị). Tên switch và vị trí không đổi hàng loạt.
type SwitchBulkRequest struct {
	IDs        []int64 `json:"ids"`
	SetCluster bool    `json:"setCluster"`
	ClusterID  *int64  `json:"clusterId"` // null = không thuộc cụm nào
	SetKind    bool    `json:"setKind"`
	Kind       string  `json:"kind"`
	SetModel   bool    `json:"setModel"`
	ModelID    int64   `json:"modelId"`
}

// SwitchKinds là các loại switch hợp lệ.
var SwitchKinds = []string{"LEAF", "Optical pair", "Management"}

func (r *SwitchBulkRequest) validate() error {
	ids, err := cleanIDs(r.IDs)
	if err != nil {
		return err
	}
	r.IDs = ids
	if r.SetKind {
		ok := false
		for _, k := range SwitchKinds {
			ok = ok || k == r.Kind
		}
		if !ok {
			return ruleErr("Loại switch không hợp lệ: %q", r.Kind)
		}
	}
	if !(r.SetCluster || r.SetKind || r.SetModel) {
		return ruleErr("Chưa chọn trường nào")
	}
	return nil
}

// PreviewSwitchBulk tính tác động của việc đổi hàng loạt switch mà không ghi gì.
func PreviewSwitchBulk(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchBulkRequest) (BulkImpact, error) {
	if err := req.validate(); err != nil {
		return BulkImpact{}, err
	}
	return runBulk(ctx, d, false, func(tx *sql.Tx) (BulkImpact, error) { return applySwitchBulk(ctx, tx, actor, req) })
}

// SwitchBulk đổi hàng loạt cụm / loại / model của switch.
// Đổi cụm: IP của server cắm vào switch giữ lại, gắn cờ nếu không còn thỏa quy tắc 1.
// Đổi model: chặn nếu khác số member, bỏ port đang có dây (quy tắc 9) hoặc chồng U (quy tắc 10).
func SwitchBulk(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchBulkRequest) (BulkImpact, error) {
	if err := req.validate(); err != nil {
		return BulkImpact{}, err
	}
	return runBulk(ctx, d, true, func(tx *sql.Tx) (BulkImpact, error) { return applySwitchBulk(ctx, tx, actor, req) })
}

type bulkSwitch struct {
	id        int64
	name      string
	kind      string
	clusterID sql.NullInt64
	cluster   sql.NullString
	modelID   int64
	model     string
	members   int
}

func applySwitchBulk(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchBulkRequest) (BulkImpact, error) {
	imp := newBulkImpact(len(req.IDs))
	var sws []bulkSwitch
	for _, id := range req.IDs {
		var s bulkSwitch
		err := tx.QueryRowContext(ctx, `
SELECT sw.id, sw.name, sw.kind, sw.cluster_id, cl.name, sw.model_id, m.name,
       (SELECT count(*) FROM switch_members mm WHERE mm.switch_id = sw.id)
  FROM switches sw JOIN switch_models m ON m.id = sw.model_id
  LEFT JOIN switch_clusters cl ON cl.id = sw.cluster_id WHERE sw.id = ?`, id).
			Scan(&s.id, &s.name, &s.kind, &s.clusterID, &s.cluster, &s.modelID, &s.model, &s.members)
		if errors.Is(err, sql.ErrNoRows) {
			return imp, ruleErr("Switch id %d không tồn tại, hãy tải lại trang", id)
		}
		if err != nil {
			return imp, err
		}
		sws = append(sws, s)
	}

	var clusterName string
	if req.SetCluster && req.ClusterID != nil {
		err := tx.QueryRowContext(ctx, `SELECT name FROM switch_clusters WHERE id = ?`, *req.ClusterID).Scan(&clusterName)
		if errors.Is(err, sql.ErrNoRows) {
			return imp, ruleErr("Cụm switch không tồn tại")
		}
		if err != nil {
			return imp, err
		}
	}

	var (
		mName                string
		mPorts, mMembers, mU int
		modelMoving          = map[int64]bool{}
		memberMoving         = map[int64]bool{}
	)
	if req.SetModel {
		err := tx.QueryRowContext(ctx, `SELECT name, ports, member_count, u_height FROM switch_models WHERE id = ?`, req.ModelID).
			Scan(&mName, &mPorts, &mMembers, &mU)
		if errors.Is(err, sql.ErrNoRows) {
			return imp, ruleErr("Model switch không tồn tại")
		}
		if err != nil {
			return imp, err
		}
		for _, s := range sws {
			if s.modelID == req.ModelID {
				continue
			}
			if s.members != mMembers {
				imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s có %d member, model %s có %d member", s.name, s.members, mName, mMembers))
				continue
			}
			var busy []string
			rows, err := tx.QueryContext(ctx, `
SELECT m.member_no, p.port_no FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
 WHERE m.switch_id = ? AND p.port_no >= ? ORDER BY m.member_no, p.port_no`, s.id, mPorts)
			if err != nil {
				return imp, err
			}
			for rows.Next() {
				var mem, num int
				if err := rows.Scan(&mem, &num); err != nil {
					rows.Close()
					return imp, err
				}
				busy = append(busy, SwitchPortName(mem, num))
			}
			if err := closeRows(rows); err != nil {
				return imp, err
			}
			if len(busy) > 0 {
				imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s: port %s đang có dây, model %s chỉ có %d port mỗi member (gỡ dây trước)",
					s.name, limitList(busy, 6), mName, mPorts))
				continue
			}
			modelMoving[s.id] = true
		}
		items, err := loadUnitItems(ctx, tx)
		if err != nil {
			return imp, err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, switch_id, u_height FROM switch_members`)
		if err != nil {
			return imp, err
		}
		for rows.Next() {
			var mid, sid int64
			var h int
			if err := rows.Scan(&mid, &sid, &h); err != nil {
				rows.Close()
				return imp, err
			}
			if modelMoving[sid] && h != mU {
				memberMoving[mid] = true
			}
		}
		if err := closeRows(rows); err != nil {
			return imp, err
		}
		if len(memberMoving) > 0 {
			imp.Blocks = append(imp.Blocks, UnitConflicts(items, func(it UnitItem) bool {
				return it.Kind == "switch" && memberMoving[it.ID]
			}, mU)...)
		}
	}

	clusterChanged := false
	changed := 0
	for _, s := range sws {
		oldV, newV := map[string]any{}, map[string]any{}
		clusterID, kind, modelID := s.clusterID, s.kind, s.modelID
		if req.SetCluster {
			var want sql.NullInt64
			if req.ClusterID != nil {
				want = sql.NullInt64{Int64: *req.ClusterID, Valid: true}
			}
			if want != s.clusterID {
				oldV["cụm"], newV["cụm"] = s.cluster.String, clusterName
				clusterID = want
				clusterChanged = true
			}
		}
		if req.SetKind && req.Kind != s.kind {
			oldV["loại"], newV["loại"] = s.kind, req.Kind
			kind = req.Kind
		}
		if modelMoving[s.id] {
			oldV["model"], newV["model"] = s.model, mName
			modelID = req.ModelID
			added, removed, err := resizeSwitchPorts(ctx, tx, s.id, mPorts)
			if err != nil {
				return imp, err
			}
			imp.PortsAdded += added
			imp.PortsRemoved += removed
			if _, err := tx.ExecContext(ctx, `UPDATE switch_members SET u_height = ? WHERE switch_id = ?`, mU, s.id); err != nil {
				return imp, err
			}
		}
		if len(newV) == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE switches SET cluster_id = ?, kind = ?, model_id = ? WHERE id = ?`,
			clusterID, kind, modelID, s.id); err != nil {
			return imp, err
		}
		id := s.id
		if err := audit.Record(ctx, tx, audit.Entry{
			Actor: actor, ObjectType: "switch", ObjectID: &id, Action: "Sửa hàng loạt", Old: oldV, New: newV,
		}); err != nil {
			return imp, err
		}
		changed++
	}
	imp.Changed = changed

	// Đổi cụm → cập nhật cờ cảnh báo IP của server đang cắm vào các switch này.
	if clusterChanged {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(sws)), ",")
		args := make([]any, len(sws))
		for i, s := range sws {
			args[i] = s.id
		}
		rows, err := tx.QueryContext(ctx, `
SELECT DISTINCT c.server_id FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
 WHERE m.switch_id IN (`+ph+`) ORDER BY c.server_id`, args...)
		if err != nil {
			return imp, err
		}
		var sids []int64
		for rows.Next() {
			var sid int64
			if err := rows.Scan(&sid); err != nil {
				rows.Close()
				return imp, err
			}
			sids = append(sids, sid)
		}
		if err := closeRows(rows); err != nil {
			return imp, err
		}
		for _, sid := range sids {
			warned, cleared, err := syncIPWarnings(ctx, tx, sid)
			if err != nil {
				return imp, err
			}
			imp.IPsFlagged += len(warned)
			imp.IPsCleared += len(cleared)
			if len(warned)+len(cleared) == 0 {
				continue
			}
			newV := map[string]any{}
			if len(warned) > 0 {
				newV["IP bị cảnh báo"] = warned
			}
			if len(cleared) > 0 {
				newV["IP hết cảnh báo"] = cleared
			}
			id := sid
			if err := audit.Record(ctx, tx, audit.Entry{
				Actor: actor, ObjectType: "server", ObjectID: &id, Action: "Cảnh báo IP do đổi cụm switch", New: newV,
			}); err != nil {
				return imp, err
			}
		}
	}
	sort.Strings(imp.Blocks)
	return imp, nil
}

// resizeSwitchPorts đưa mọi member của switch về đúng `ports` port (0..ports-1).
// Port bị bỏ đã được kiểm không có dây.
func resizeSwitchPorts(ctx context.Context, tx *sql.Tx, switchID int64, ports int) (added, removed int, err error) {
	res, err := tx.ExecContext(ctx, `
DELETE FROM switch_ports WHERE port_no >= ? AND member_id IN (SELECT id FROM switch_members WHERE switch_id = ?)`, ports, switchID)
	if err != nil {
		return 0, 0, err
	}
	n, _ := res.RowsAffected()
	removed = int(n)
	res, err = tx.ExecContext(ctx, `
WITH RECURSIVE n(x) AS (SELECT 0 UNION ALL SELECT x + 1 FROM n WHERE x + 1 < ?)
INSERT INTO switch_ports(member_id, port_no)
SELECT m.id, n.x FROM switch_members m, n
 WHERE m.switch_id = ?
   AND NOT EXISTS (SELECT 1 FROM switch_ports p WHERE p.member_id = m.id AND p.port_no = n.x)`, ports, switchID)
	if err != nil {
		return 0, 0, err
	}
	n, _ = res.RowsAffected()
	return int(n), removed, nil
}

// ClusterRow là một cụm switch.
type ClusterRow struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SwitchCount int    `json:"switchCount"`
}

// ListClusters trả về các cụm switch.
func ListClusters(ctx context.Context, q Querier) ([]ClusterRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT c.id, c.name, (SELECT count(*) FROM switches s WHERE s.cluster_id = c.id) FROM switch_clusters c ORDER BY c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClusterRow{}
	for rows.Next() {
		var c ClusterRow
		if err := rows.Scan(&c.ID, &c.Name, &c.SwitchCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
