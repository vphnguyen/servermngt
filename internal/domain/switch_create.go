package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// SwitchCreate là yêu cầu thêm một switch (role Quản trị).
// Members: vị trí từng member theo thứ tự member 0, 1, …; số phần tử phải bằng số member của model.
type SwitchCreate struct {
	Name      string      `json:"name"`
	ClusterID *int64      `json:"clusterId"` // null = không thuộc cụm
	Kind      string      `json:"kind"`
	ModelID   int64       `json:"modelId"`
	Members   []Placement `json:"members"`
}

// PreviewCreateSwitch kiểm tra việc thêm switch mà không ghi gì.
func PreviewCreateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return createSwitch(ctx, tx, actor, req, imp) })
}

// CreateSwitch thêm switch mới: tạo member theo model, mỗi member đủ số lỗ của model (quy tắc 10: không chồng U).
func CreateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return createSwitch(ctx, tx, actor, req, imp) })
}

func createSwitch(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchCreate, imp *PlaceImpact) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return ruleErr("Nhập tên switch (chưa có tên thật thì dùng tên tạm bắt đầu bằng TMP-)")
	}
	if len([]rune(name)) > 100 {
		return ruleErr("Tên switch quá dài (tối đa 100 ký tự)")
	}
	kindOK := false
	for _, k := range SwitchKinds {
		kindOK = kindOK || k == req.Kind
	}
	if !kindOK {
		return ruleErr("Chọn loại switch (%s)", strings.Join(SwitchKinds, ", "))
	}
	var dup string
	err := tx.QueryRowContext(ctx, `SELECT name FROM switches WHERE lower(name) = lower(?)`, name).Scan(&dup)
	if err == nil {
		return ruleErr("Switch %s đã có trong hệ thống", dup)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var model string
	var ports, members, uHeight int
	err = tx.QueryRowContext(ctx, `SELECT name, ports, member_count, u_height FROM switch_models WHERE id = ?`, req.ModelID).
		Scan(&model, &ports, &members, &uHeight)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Chọn model switch")
	}
	if err != nil {
		return err
	}
	members = max(members, 1)
	if len(req.Members) != members {
		return ruleErr("Model %s có %d member: cần khai báo vị trí cho đủ %d member", model, members, members)
	}
	var cluster string
	if req.ClusterID != nil {
		err := tx.QueryRowContext(ctx, `SELECT name FROM switch_clusters WHERE id = ?`, *req.ClusterID).Scan(&cluster)
		if errors.Is(err, sql.ErrNoRows) {
			return ruleErr("Cụm switch không tồn tại")
		}
		if err != nil {
			return err
		}
	}

	isTemp := strings.HasPrefix(strings.ToUpper(name), "TMP-")
	res, err := tx.ExecContext(ctx, `INSERT INTO switches(name, name_is_temp, cluster_id, model_id, kind) VALUES (?, ?, ?, ?, ?)`,
		name, isTemp, req.ClusterID, req.ModelID, req.Kind)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	// Đặt từng member rồi mới kiểm member sau, để hai member của cùng switch cũng không chồng U lên nhau.
	locs := make([]string, 0, members)
	for i, p := range req.Members {
		rack, err := loadRack(ctx, tx, p.RackID)
		if err != nil {
			return err
		}
		loc := FormatLocation(rack.room, rack.code, p.UStart, uHeight)
		if members > 1 {
			loc = fmt.Sprintf("member %d: %s", i, loc)
		}
		locs = append(locs, loc)
		blocks, err := placementBlocks(ctx, tx, 0, uHeight, rack, p.UStart)
		if err != nil {
			return err
		}
		imp.Blocks = append(imp.Blocks, blocks...)
		if _, err := tx.ExecContext(ctx, `INSERT INTO switch_members(switch_id, member_no, rack_id, u_start, u_height) VALUES (?, ?, ?, ?, ?)`,
			id, i, p.RackID, p.UStart, uHeight); err != nil {
			return err
		}
	}
	imp.To = strings.Join(locs, "; ")
	if len(imp.Blocks) > 0 {
		return nil
	}
	if _, _, err := resizeSwitchPorts(ctx, tx, id, ports); err != nil {
		return err
	}
	// Phân bậc vị trí: switch phải nằm trong vị trí khai báo của cụm.
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch", ObjectID: &id, Action: "Thêm switch",
		New: map[string]any{"tên": name, "cụm": cluster, "loại": req.Kind, "model": model, "vị trí": imp.To},
	})
}
