package domain

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Giới hạn điện áp site chấp nhận được (V). Ngoài khoảng này gần như chắc chắn là nhập nhầm.
const (
	minVoltage = 100
	maxVoltage = 480
	maxNameLen = 100
)

// BuildingRow là một building trong màn Settings.
type BuildingRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	RoomCount int    `json:"roomCount"`
	RackCount int    `json:"rackCount"`
	IsDefault bool   `json:"isDefault"` // "Chưa rõ": không xóa được
}

// SiteRow là một site kèm các building của nó.
type SiteRow struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	VoltageV  float64       `json:"voltageV"`
	IsDefault bool          `json:"isDefault"`
	Buildings []BuildingRow `json:"buildings"`
}

// ListSites trả về mọi site và building, xếp theo tên.
func ListSites(ctx context.Context, q Querier) ([]SiteRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, voltage_v, is_default FROM sites ORDER BY is_default, name, id`)
	if err != nil {
		return nil, err
	}
	out := []SiteRow{}
	idx := map[int64]int{}
	for rows.Next() {
		var s SiteRow
		if err := rows.Scan(&s.ID, &s.Name, &s.VoltageV, &s.IsDefault); err != nil {
			rows.Close()
			return nil, err
		}
		s.Buildings = []BuildingRow{}
		idx[s.ID] = len(out)
		out = append(out, s)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `
		SELECT b.id, b.site_id, b.name, b.is_default,
		       (SELECT count(*) FROM rooms rm WHERE rm.building_id = b.id),
		       (SELECT count(*) FROM racks r JOIN rooms rm ON rm.id = r.room_id WHERE rm.building_id = b.id)
		  FROM buildings b ORDER BY b.is_default, b.name, b.id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var b BuildingRow
		var siteID int64
		if err := rows.Scan(&b.ID, &siteID, &b.Name, &b.IsDefault, &b.RoomCount, &b.RackCount); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[siteID]; ok {
			out[i].Buildings = append(out[i].Buildings, b)
		}
	}
	return out, closeRows(rows)
}

// SiteUpdate là dữ liệu sửa site.
type SiteUpdate struct {
	Name     string  `json:"name"`
	VoltageV float64 `json:"voltageV"`
}

func cleanName(name, what string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ruleErr("Tên %s không được để trống", what)
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return "", ruleErr("Tên %s dài quá %d ký tự", what, maxNameLen)
	}
	return name, nil
}

// UpdateSite đổi tên và điện áp site (role Quản trị, kiểm ở API). Ghi history trong cùng transaction.
func UpdateSite(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SiteUpdate) error {
	name, err := cleanName(req.Name, "site")
	if err != nil {
		return err
	}
	if math.IsNaN(req.VoltageV) || req.VoltageV < minVoltage || req.VoltageV > maxVoltage {
		return ruleErr("Điện áp phải trong khoảng %d–%d V", minVoltage, maxVoltage)
	}

	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldName string
	var oldV float64
	err = tx.QueryRowContext(ctx, `SELECT name, voltage_v FROM sites WHERE id = ?`, id).Scan(&oldName, &oldV)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if oldName == name && oldV == req.VoltageV {
		return nil
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sites WHERE name = ? AND id <> ?`, name, id).Scan(&dup); err != nil {
		return err
	}
	if dup > 0 {
		return ruleErr("Đã có site tên %q", name)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sites SET name = ?, voltage_v = ? WHERE id = ?`, name, req.VoltageV, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "site", ObjectID: &id, Action: "Sửa site",
		Old: map[string]any{"tên": oldName, "điện áp (V)": oldV},
		New: map[string]any{"tên": name, "điện áp (V)": req.VoltageV},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// BuildingUpdate là dữ liệu sửa building. SiteID = 0: giữ site hiện tại.
type BuildingUpdate struct {
	Name   string `json:"name"`
	SiteID int64  `json:"siteId"`
}

// UpdateBuilding đổi tên và/hoặc chuyển building sang site khác (tên không trùng trong site đích).
// Building mặc định phải ở lại site mặc định. Ghi history trong cùng transaction.
func UpdateBuilding(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req BuildingUpdate) error {
	name, err := cleanName(req.Name, "building")
	if err != nil {
		return err
	}

	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldName, oldSite string
	var siteID int64
	var isDefault bool
	err = tx.QueryRowContext(ctx,
		`SELECT b.name, b.site_id, b.is_default, s.name FROM buildings b JOIN sites s ON s.id = b.site_id WHERE b.id = ?`, id).
		Scan(&oldName, &siteID, &isDefault, &oldSite)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	newSiteID, newSite := siteID, oldSite
	if req.SiteID != 0 && req.SiteID != siteID {
		if isDefault {
			return ruleErr("Building mặc định phải thuộc site mặc định, không chuyển site được")
		}
		err = tx.QueryRowContext(ctx, `SELECT name FROM sites WHERE id = ?`, req.SiteID).Scan(&newSite)
		if errors.Is(err, sql.ErrNoRows) {
			return ruleErr("Site không tồn tại")
		}
		if err != nil {
			return err
		}
		newSiteID = req.SiteID
	}
	if oldName == name && newSiteID == siteID {
		return nil
	}
	var dup int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM buildings WHERE site_id = ? AND name = ? AND id <> ?`, newSiteID, name, id).Scan(&dup); err != nil {
		return err
	}
	if dup > 0 {
		return ruleErr("Site %s đã có building tên %q", newSite, name)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE buildings SET name = ?, site_id = ? WHERE id = ?`, name, newSiteID, id); err != nil {
		return err
	}
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "building", ObjectID: &id, Action: "Sửa building",
		Old: map[string]string{"tên": oldName, "site": oldSite},
		New: map[string]string{"tên": name, "site": newSite},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
