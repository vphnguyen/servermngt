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

// SwitchDetail là thông tin một switch để điền sẵn form sửa.
type SwitchDetail struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	ClusterID *int64      `json:"clusterId"`
	ModelID   int64       `json:"modelId"`
	Members   []Placement `json:"members"` // theo thứ tự member 0, 1, …
	PortsUsed int         `json:"portsUsed"`
}

// rowQuerier: *sql.DB hoặc *sql.Tx.
type rowQuerier interface {
	Querier
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// GetSwitch trả về tên, cụm, model và vị trí từng member của switch.
func GetSwitch(ctx context.Context, q rowQuerier, id int64) (SwitchDetail, error) {
	s := SwitchDetail{ID: id, Members: []Placement{}}
	err := q.QueryRowContext(ctx, `SELECT name, cluster_id, model_id FROM switches WHERE id = ?`, id).
		Scan(&s.Name, &s.ClusterID, &s.ModelID)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	rows, err := q.QueryContext(ctx, `SELECT rack_id, u_start FROM switch_members WHERE switch_id = ? ORDER BY member_no`, id)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Placement
		if err := rows.Scan(&p.RackID, &p.UStart); err != nil {
			return s, err
		}
		s.Members = append(s.Members, p)
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	err = q.QueryRowContext(ctx, `
SELECT count(*) FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
 WHERE m.switch_id = ?`, id).Scan(&s.PortsUsed)
	return s, err
}

// SwitchEdit là yêu cầu sửa tên và vị trí (rack, U) từng member của một switch (role Quản trị).
// Cụm và model đổi ở form sửa hàng loạt (SwitchBulk). Dây đang cắm giữ nguyên khi đổi vị trí.
type SwitchEdit struct {
	Name    string      `json:"name"`
	Members []Placement `json:"members"`
}

// PreviewUpdateSwitch kiểm tra việc sửa switch mà không ghi gì.
func PreviewUpdateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SwitchEdit) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return updateSwitch(ctx, tx, actor, id, req, imp) })
}

// UpdateSwitch đổi tên / vị trí switch. Chặn trùng tên, chồng U (quy tắc 10), vượt nóc rack,
// và switch nằm ngoài vị trí khai báo của cụm.
func UpdateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SwitchEdit) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return updateSwitch(ctx, tx, actor, id, req, imp) })
}

type switchMemberRow struct {
	id     int64
	no     int
	rackID int64
	uStart int
	uH     int
}

func updateSwitch(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req SwitchEdit, imp *PlaceImpact) error {
	var oldName string
	err := tx.QueryRowContext(ctx, `SELECT name FROM switches WHERE id = ?`, id).Scan(&oldName)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return ruleErr("Nhập tên switch (chưa có tên thật thì dùng tên tạm bắt đầu bằng TMP-)")
	}
	if len([]rune(name)) > 100 {
		return ruleErr("Tên switch quá dài (tối đa 100 ký tự)")
	}
	var dup string
	err = tx.QueryRowContext(ctx, `SELECT name FROM switches WHERE lower(name) = lower(?) AND id <> ?`, name, id).Scan(&dup)
	if err == nil {
		return ruleErr("Switch %s đã có trong hệ thống", dup)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	rows, err := tx.QueryContext(ctx, `SELECT id, member_no, rack_id, u_start, u_height FROM switch_members WHERE switch_id = ? ORDER BY member_no`, id)
	if err != nil {
		return err
	}
	var members []switchMemberRow
	for rows.Next() {
		var m switchMemberRow
		if err := rows.Scan(&m.id, &m.no, &m.rackID, &m.uStart, &m.uH); err != nil {
			rows.Close()
			return err
		}
		members = append(members, m)
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	if len(req.Members) != len(members) {
		return ruleErr("Switch có %d member: cần khai báo vị trí cho đủ %d member", len(members), len(members))
	}

	own := map[int64]bool{}
	for _, m := range members {
		own[m.id] = true
	}
	items, err := loadUnitItems(ctx, tx)
	if err != nil {
		return err
	}
	type span struct {
		rack       rackInfo
		start, end int
	}
	var placed []span
	var oldLocs, newLocs []string
	moved := false
	for i, m := range members {
		p := req.Members[i]
		oldRack, err := loadRack(ctx, tx, m.rackID)
		if err != nil {
			return err
		}
		rack, err := loadRack(ctx, tx, p.RackID)
		if err != nil {
			return err
		}
		h := max(m.uH, 1)
		oldLoc := FormatLocation(oldRack.room, oldRack.code, m.uStart, h)
		newLoc := FormatLocation(rack.room, rack.code, p.UStart, h)
		if len(members) > 1 {
			oldLoc = fmt.Sprintf("member %d: %s", m.no, oldLoc)
			newLoc = fmt.Sprintf("member %d: %s", m.no, newLoc)
		}
		oldLocs = append(oldLocs, oldLoc)
		newLocs = append(newLocs, newLoc)
		if p.RackID == m.rackID && p.UStart == m.uStart {
			placed = append(placed, span{rack, p.UStart, p.UStart + h - 1})
			continue
		}
		moved = true
		label := rack.room + "." + rack.code
		end := p.UStart + h - 1
		if p.UStart < 1 {
			imp.Blocks = append(imp.Blocks, "U bắt đầu phải ≥ 1")
			continue
		}
		if end > rack.uCount {
			imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s: U%d–U%d vượt quá %dU của rack", label, p.UStart, end, rack.uCount))
		}
		for _, it := range items {
			if it.RackID != rack.id || (it.Kind == "switch" && own[it.ID]) {
				continue
			}
			itEnd := it.UStart + max(it.UHeight, 1) - 1
			if p.UStart <= itEnd && it.UStart <= end {
				imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s: U%d–U%d chồng lên %s %s (U%d–U%d)", label, p.UStart, end, it.Kind, it.Label, it.UStart, itEnd))
			}
		}
		for _, o := range placed {
			if o.rack.id == rack.id && p.UStart <= o.end && o.start <= end {
				imp.Blocks = append(imp.Blocks, fmt.Sprintf("%s: các member của switch chồng U lên nhau (U%d–U%d)", label, p.UStart, end))
			}
		}
		placed = append(placed, span{rack, p.UStart, end})
		if _, err := tx.ExecContext(ctx, `UPDATE switch_members SET rack_id = ?, u_start = ? WHERE id = ?`, p.RackID, p.UStart, m.id); err != nil {
			return err
		}
	}
	sort.Strings(imp.Blocks)
	imp.From = strings.Join(oldLocs, "; ")
	imp.To = strings.Join(newLocs, "; ")
	if len(imp.Blocks) > 0 {
		return nil
	}
	if name == oldName && !moved {
		return ruleErr("Chưa có thay đổi nào")
	}
	if name != oldName {
		isTemp := strings.HasPrefix(strings.ToUpper(name), "TMP-")
		if _, err := tx.ExecContext(ctx, `UPDATE switches SET name = ?, name_is_temp = ? WHERE id = ?`, name, isTemp, id); err != nil {
			return err
		}
	}
	// Phân bậc vị trí: switch phải nằm trong vị trí khai báo của cụm.
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	oldV, newV := map[string]any{}, map[string]any{}
	if name != oldName {
		oldV["tên"], newV["tên"] = oldName, name
	}
	if moved {
		oldV["vị trí"], newV["vị trí"] = imp.From, imp.To
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch", ObjectID: &id, Action: "Sửa switch", Old: oldV, New: newV,
	})
}

// DeleteSwitch xóa switch cùng member và lỗ cắm. Chặn nếu còn dây cắm vào switch (quy tắc 9: gỡ dây trước).
func DeleteSwitch(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	s, err := GetSwitch(ctx, tx, id)
	if err != nil {
		return err
	}
	if s.PortsUsed > 0 {
		return ruleErr("Switch %s còn %d dây đang cắm: gỡ dây trước khi xóa", s.Name, s.PortsUsed)
	}
	var cluster, model sql.NullString
	if err := tx.QueryRowContext(ctx, `
SELECT c.name, m.name FROM switches sw JOIN switch_models m ON m.id = sw.model_id
  LEFT JOIN switch_clusters c ON c.id = sw.cluster_id WHERE sw.id = ?`, id).Scan(&cluster, &model); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
SELECT m.member_no, rm.code, r.code, m.u_start, m.u_height FROM switch_members m
  JOIN racks r ON r.id = m.rack_id JOIN rooms rm ON rm.id = r.room_id
 WHERE m.switch_id = ? ORDER BY m.member_no`, id)
	if err != nil {
		return err
	}
	var locs []string
	for rows.Next() {
		var no, u, h int
		var room, rack string
		if err := rows.Scan(&no, &room, &rack, &u, &h); err != nil {
			rows.Close()
			return err
		}
		loc := FormatLocation(room, rack, u, h)
		if len(s.Members) > 1 {
			loc = fmt.Sprintf("member %d: %s", no, loc)
		}
		locs = append(locs, loc)
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	// switch_members, switch_ports xóa theo ON DELETE CASCADE.
	if _, err := tx.ExecContext(ctx, `DELETE FROM switches WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch", ObjectID: &id, Action: "Xóa switch",
		Old: map[string]any{"tên": s.Name, "cụm": cluster.String, "model": model.String, "vị trí": strings.Join(locs, "; ")},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
