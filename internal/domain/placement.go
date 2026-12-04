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

// Đặt server vào rack: thêm server mới, chuyển server (quy tắc 6), khôi phục server thu hồi (quy tắc 7).
// Cả ba đều kiểm tra U (quy tắc 10) và báo rack vượt ngưỡng công suất (quy tắc 11).

// Placement là vị trí đích.
type Placement struct {
	RackID int64 `json:"rackId"`
	UStart int   `json:"uStart"`
}

// PlaceImpact là tác động của việc đặt server; Blocks khác rỗng → không lưu được.
type PlaceImpact struct {
	From          string            `json:"from"` // vị trí cũ, "" nếu chưa có
	To            string            `json:"to"`
	IPsDeleted    []string          `json:"ipsDeleted"`
	CablesRemoved []string          `json:"cablesRemoved"`
	RacksOver     []RackPowerChange `json:"racksOver"`
	Blocks        []string          `json:"blocks"`
	ServerID      int64             `json:"serverId,omitempty"` // id server vừa tạo
}

func newPlaceImpact() PlaceImpact {
	return PlaceImpact{IPsDeleted: []string{}, CablesRemoved: []string{}, RacksOver: []RackPowerChange{}, Blocks: []string{}}
}

type rackInfo struct {
	id     int64
	room   string
	code   string
	uCount int
}

func loadRack(ctx context.Context, tx *sql.Tx, id int64) (rackInfo, error) {
	r := rackInfo{id: id}
	err := tx.QueryRowContext(ctx, `SELECT rm.code, r.code, r.u_count FROM racks r JOIN rooms rm ON rm.id = r.room_id WHERE r.id = ?`, id).
		Scan(&r.room, &r.code, &r.uCount)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ruleErr("Rack không tồn tại, hãy tải lại trang")
	}
	return r, err
}

// placementBlocks kiểm tra server (selfID, 0 = server mới) cao uHeight đặt tại p: U hợp lệ, không vượt nóc, không chồng U.
func placementBlocks(ctx context.Context, tx *sql.Tx, selfID int64, uHeight int, rack rackInfo, u int) ([]string, error) {
	var out []string
	uHeight = max(uHeight, 1)
	end := u + uHeight - 1
	label := rack.room + "." + rack.code
	if u < 1 {
		return []string{"U bắt đầu phải ≥ 1"}, nil
	}
	if end > rack.uCount {
		out = append(out, fmt.Sprintf("%s: U%d–U%d vượt quá %dU của rack", label, u, end, rack.uCount))
	}
	items, err := loadUnitItems(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.RackID != rack.id || (it.Kind == "server" && it.ID == selfID) {
			continue
		}
		itEnd := it.UStart + max(it.UHeight, 1) - 1
		if u <= itEnd && it.UStart <= end {
			what := "server"
			if it.Kind == "switch" {
				what = "switch"
			}
			out = append(out, fmt.Sprintf("%s: U%d–U%d chồng lên %s %s (U%d–U%d)", label, u, end, what, it.Label, it.UStart, itEnd))
		}
	}
	sort.Strings(out)
	return out, nil
}

// runPlace chạy apply trong transaction: preview → rollback; lưu → commit nếu không bị chặn.
func runPlace(ctx context.Context, d *db.DB, commit bool, apply func(tx *sql.Tx, imp *PlaceImpact) error) (PlaceImpact, error) {
	imp := newPlaceImpact()
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return imp, err
	}
	defer tx.Rollback()
	before, err := rackPowerMap(ctx, tx)
	if err != nil {
		return imp, err
	}
	if err := apply(tx, &imp); err != nil {
		return imp, err
	}
	after, err := rackPowerMap(ctx, tx)
	if err != nil {
		return imp, err
	}
	if over := racksNewlyOver(before, after); over != nil {
		imp.RacksOver = over
	}
	if !commit {
		return imp, nil
	}
	if len(imp.Blocks) > 0 {
		return imp, ruleErr("Không lưu được: %s", strings.Join(imp.Blocks, "; "))
	}
	return imp, tx.Commit()
}

type placeServer struct {
	id      int64
	serial  string
	uHeight int
	rackID  sql.NullInt64
	uStart  sql.NullInt64
	manual  sql.NullString
	loc     string
}

func (s placeServer) retired() bool { return !s.rackID.Valid || s.manual.String == StatusRetired }

func loadPlaceServer(ctx context.Context, tx *sql.Tx, id int64) (placeServer, error) {
	var s placeServer
	var room, rack sql.NullString
	err := tx.QueryRowContext(ctx, `
SELECT s.id, s.serial, m.u_height, s.rack_id, s.u_start, s.manual_status, rm.code, r.code
  FROM servers s JOIN server_models m ON m.id = s.model_id
  LEFT JOIN racks r ON r.id = s.rack_id LEFT JOIN rooms rm ON rm.id = r.room_id
 WHERE s.id = ?`, id).Scan(&s.id, &s.serial, &s.uHeight, &s.rackID, &s.uStart, &s.manual, &room, &rack)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	if room.Valid && s.uStart.Valid {
		s.loc = FormatLocation(room.String, rack.String, int(s.uStart.Int64), s.uHeight)
	}
	return s, nil
}

// ---------- Chuyển server (quy tắc 6) ----------

// PreviewMoveServer tính tác động của việc chuyển server mà không ghi gì.
func PreviewMoveServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64, p Placement) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return moveServer(ctx, tx, actor, id, p, imp) })
}

// MoveServer chuyển server sang vị trí mới: xóa toàn bộ IP (kể cả mgmt), gỡ mọi dây, ghi lịch sử.
func MoveServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64, p Placement) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return moveServer(ctx, tx, actor, id, p, imp) })
}

func moveServer(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, p Placement, imp *PlaceImpact) error {
	s, err := loadPlaceServer(ctx, tx, id)
	if err != nil {
		return err
	}
	if s.retired() {
		return ruleErr("Server đã thu hồi: dùng \"Khôi phục\" để khai báo lại vị trí")
	}
	rack, err := loadRack(ctx, tx, p.RackID)
	if err != nil {
		return err
	}
	imp.From = s.loc
	imp.To = FormatLocation(rack.room, rack.code, p.UStart, s.uHeight)
	if s.rackID.Int64 == p.RackID && int(s.uStart.Int64) == p.UStart {
		imp.Blocks = append(imp.Blocks, "Vị trí mới trùng vị trí hiện tại")
		return nil
	}
	blocks, err := placementBlocks(ctx, tx, s.id, s.uHeight, rack, p.UStart)
	if err != nil {
		return err
	}
	imp.Blocks = append(imp.Blocks, blocks...)

	ips, err := serverIPs(ctx, tx, s.id, []string{"Data", "Mgmt"})
	if err != nil {
		return err
	}
	cables, err := serverCables(ctx, tx, s.id, []string{"Data", "Mgmt"})
	if err != nil {
		return err
	}
	imp.IPsDeleted = append(imp.IPsDeleted, ipAddrs(ips)...)
	imp.CablesRemoved = append(imp.CablesRemoved, cableLabels(cables)...)
	if len(imp.Blocks) > 0 {
		return nil
	}
	if err := deleteIPs(ctx, tx, ips); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE server_id = ?`, s.id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE servers SET rack_id = ?, u_start = ? WHERE id = ?`, p.RackID, p.UStart, s.id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &s.id, Action: "Chuyển server",
		Old: map[string]any{"vị trí": s.loc, "IP": ipAddrs(ips), "dây": cableLabels(cables)},
		New: map[string]any{"vị trí": imp.To},
	})
}

// ---------- Khôi phục server thu hồi (quy tắc 7) ----------

// PreviewRestoreServer kiểm tra việc khôi phục mà không ghi gì.
func PreviewRestoreServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64, p Placement) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return restoreServer(ctx, tx, actor, id, p, imp) })
}

// RestoreServer đưa server thu hồi về danh sách hiện hữu tại vị trí mới. Dây và IP khai báo lại sau.
func RestoreServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64, p Placement) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return restoreServer(ctx, tx, actor, id, p, imp) })
}

func restoreServer(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, p Placement, imp *PlaceImpact) error {
	s, err := loadPlaceServer(ctx, tx, id)
	if err != nil {
		return err
	}
	if !s.retired() {
		return ruleErr("Server đang hoạt động, không cần khôi phục")
	}
	rack, err := loadRack(ctx, tx, p.RackID)
	if err != nil {
		return err
	}
	imp.To = FormatLocation(rack.room, rack.code, p.UStart, s.uHeight)
	blocks, err := placementBlocks(ctx, tx, s.id, s.uHeight, rack, p.UStart)
	if err != nil {
		return err
	}
	imp.Blocks = append(imp.Blocks, blocks...)
	if len(imp.Blocks) > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE servers SET rack_id = ?, u_start = ?, manual_status = NULL WHERE id = ?`,
		p.RackID, p.UStart, s.id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &s.id, Action: "Khôi phục server",
		Old: map[string]any{"trạng thái": StatusRetired},
		New: map[string]any{"vị trí": imp.To},
	})
}

// ---------- Thêm server ----------

// ServerCreate là dữ liệu thêm một server.
type ServerCreate struct {
	Serial  string `json:"serial"`
	ModelID int64  `json:"modelId"`
	Group    string `json:"group"`
	Function string `json:"function"`
	Note     string `json:"note"`
	Placement
}

// PreviewCreateServer kiểm tra việc thêm server mà không ghi gì.
func PreviewCreateServer(ctx context.Context, d *db.DB, actor audit.Actor, req ServerCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return createServer(ctx, tx, actor, req, imp) })
}

// CreateServer thêm server mới vào rack (role Vận hành).
func CreateServer(ctx context.Context, d *db.DB, actor audit.Actor, req ServerCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return createServer(ctx, tx, actor, req, imp) })
}

func createServer(ctx context.Context, tx *sql.Tx, actor audit.Actor, req ServerCreate, imp *PlaceImpact) error {
	serial := strings.TrimSpace(req.Serial)
	group := strings.TrimSpace(req.Group)
	fn := strings.TrimSpace(req.Function)
	note := strings.TrimSpace(req.Note)
	if serial == "" {
		return ruleErr("Nhập serial (chưa có serial thật thì dùng serial tạm bắt đầu bằng TMP-)")
	}
	if len([]rune(serial)) > 100 {
		return ruleErr("Serial quá dài (tối đa 100 ký tự)")
	}
	var dup string
	err := tx.QueryRowContext(ctx, `SELECT serial FROM servers WHERE lower(serial) = lower(?)`, serial).Scan(&dup)
	if err == nil {
		return ruleErr("Serial %s đã có trong hệ thống", dup)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var model string
	var uHeight int
	err = tx.QueryRowContext(ctx, `SELECT name, u_height FROM server_models WHERE id = ?`, req.ModelID).Scan(&model, &uHeight)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Chọn model server")
	}
	if err != nil {
		return err
	}
	rack, err := loadRack(ctx, tx, req.RackID)
	if err != nil {
		return err
	}
	imp.To = FormatLocation(rack.room, rack.code, req.UStart, uHeight)
	blocks, err := placementBlocks(ctx, tx, 0, uHeight, rack, req.UStart)
	if err != nil {
		return err
	}
	imp.Blocks = append(imp.Blocks, blocks...)
	if len(imp.Blocks) > 0 {
		return nil
	}
	isTemp := strings.HasPrefix(strings.ToUpper(serial), "TMP-")
	res, err := tx.ExecContext(ctx,
		`INSERT INTO servers(serial, serial_is_temp, group_name, function_name, note, model_id, rack_id, u_start) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		serial, isTemp, nullStr(group), nullStr(fn), nullStr(note), req.ModelID, req.RackID, req.UStart)
	if err != nil {
		return err
	}
	if imp.ServerID, err = res.LastInsertId(); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &imp.ServerID, Action: "Thêm server",
		New: map[string]any{"serial": serial, "model": model, "vị trí": imp.To, "nhóm": group, "function": fn, "ghi chú": note},
	})
}
