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

// SwitchCreate là yêu cầu thêm switch (role Quản trị).
// Members: vị trí từng member theo thứ tự member 0, 1, …; số phần tử phải bằng số member của model.
// Thêm trên web, model ≥ 2 member tạo mỗi member thành một switch riêng (1 member, lỗ 0/0/n),
// tên = Name + hậu tố theo NameBy: "index" (mặc định) → -01, -02…; "unit" → -U{U bắt đầu}.
type SwitchCreate struct {
	Name      string      `json:"name"`
	ClusterID *int64      `json:"clusterId"` // null = không thuộc cụm
	ModelID   int64       `json:"modelId"`
	Members   []Placement `json:"members"`
	NameBy    string      `json:"nameBy"` // "index" | "unit"
}

// PreviewCreateSwitch kiểm tra việc thêm switch mà không ghi gì.
func PreviewCreateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, false, func(tx *sql.Tx, imp *PlaceImpact) error { return createSwitchesSplit(ctx, tx, actor, req, imp) })
}

// CreateSwitch thêm switch mới (quy tắc 10: không chồng U). Model nhiều member: tạo mỗi member một switch riêng.
func CreateSwitch(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchCreate) (PlaceImpact, error) {
	return runPlace(ctx, d, true, func(tx *sql.Tx, imp *PlaceImpact) error { return createSwitchesSplit(ctx, tx, actor, req, imp) })
}

// SplitSwitchNames trả về tên từng switch khi tách model nhiều member: theo chỉ số (-01, -02…) hoặc theo U bắt đầu (-U12).
func SplitSwitchNames(base, nameBy string, members []Placement) []string {
	out := make([]string, len(members))
	for i, p := range members {
		if nameBy == "unit" {
			out[i] = fmt.Sprintf("%s-U%d", base, p.UStart)
		} else {
			out[i] = fmt.Sprintf("%s-%02d", base, i+1)
		}
	}
	return out
}

// createSwitchesSplit: model 1 member (hoặc khai báo sai số member) đi thẳng createSwitch;
// model N member: N switch riêng, mỗi switch 1 member (switch thứ i là member i: lỗ {i}/0/n), cùng model và cụm.
func createSwitchesSplit(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchCreate, imp *PlaceImpact) error {
	var members int
	err := tx.QueryRowContext(ctx, `SELECT member_count FROM switch_models WHERE id = ?`, req.ModelID).Scan(&members)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if members <= 1 || len(req.Members) != members {
		return createSwitch(ctx, tx, actor, req, imp)
	}
	if req.NameBy != "" && req.NameBy != "index" && req.NameBy != "unit" {
		return ruleErr("Cách đặt tên không hợp lệ: %q", req.NameBy)
	}
	base := strings.TrimSpace(req.Name)
	if base == "" {
		return ruleErr("Nhập tên switch (chưa có tên thật thì dùng tên tạm bắt đầu bằng TMP-)")
	}
	names := SplitSwitchNames(base, req.NameBy, req.Members)
	seen := map[string]bool{}
	for _, n := range names {
		if seen[strings.ToLower(n)] {
			return ruleErr("Hai switch cùng tên %s (cùng U bắt đầu): chọn đặt tên theo chỉ số", n)
		}
		seen[strings.ToLower(n)] = true
	}
	locs := make([]string, 0, len(names))
	for i, n := range names {
		one := PlaceImpact{}
		if err := createSwitchN(ctx, tx, actor, SwitchCreate{Name: n, ClusterID: req.ClusterID, ModelID: req.ModelID,
			Members: req.Members[i : i+1]}, &one, 1, i); err != nil {
			return err
		}
		imp.Blocks = append(imp.Blocks, one.Blocks...)
		locs = append(locs, n+": "+one.To)
	}
	imp.To = strings.Join(locs, "; ")
	return nil
}

// createSwitch tạo một switch có đủ member theo model (import Excel giữ cách này).
func createSwitch(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchCreate, imp *PlaceImpact) error {
	return createSwitchN(ctx, tx, actor, req, imp, 0, 0)
}

// createSwitchN: wantMembers > 0 ép số member (switch tách từ model nhiều member); 0 = theo model.
// firstMember: số member đầu tiên — switch tách thứ i giữ số member i của model (lỗ {i}/0/n).
func createSwitchN(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchCreate, imp *PlaceImpact, wantMembers, firstMember int) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return ruleErr("Nhập tên switch (chưa có tên thật thì dùng tên tạm bắt đầu bằng TMP-)")
	}
	if len([]rune(name)) > 100 {
		return ruleErr("Tên switch quá dài (tối đa 100 ký tự)")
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
	if wantMembers > 0 {
		members = wantMembers
	}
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
	res, err := tx.ExecContext(ctx, `INSERT INTO switches(name, name_is_temp, cluster_id, model_id) VALUES (?, ?, ?, ?)`,
		name, isTemp, req.ClusterID, req.ModelID)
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
			loc = fmt.Sprintf("member %d: %s", firstMember+i, loc)
		}
		locs = append(locs, loc)
		blocks, err := placementBlocks(ctx, tx, 0, uHeight, rack, p.UStart)
		if err != nil {
			return err
		}
		imp.Blocks = append(imp.Blocks, blocks...)
		if _, err := tx.ExecContext(ctx, `INSERT INTO switch_members(switch_id, member_no, rack_id, u_start, u_height) VALUES (?, ?, ?, ?, ?)`,
			id, firstMember+i, p.RackID, p.UStart, uHeight); err != nil {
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
		New: map[string]any{"tên": name, "cụm": cluster, "model": model, "vị trí": imp.To},
	})
}
