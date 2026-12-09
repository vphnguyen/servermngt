package domain

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Tên site/building mặc định ("Chưa rõ"): nhận building/DC của site/building bị xóa, không xóa được.
const (
	DefaultSiteName     = "Chưa rõ (site)"
	DefaultBuildingName = "Chưa rõ (building)"
	defaultVoltage      = 230
)

func checkVoltage(v float64) error {
	if math.IsNaN(v) || v < minVoltage || v > maxVoltage {
		return ruleErr("Điện áp phải trong khoảng %d–%d V", minVoltage, maxVoltage)
	}
	return nil
}

// ensureDefaultSite trả về id site mặc định, tạo nếu chưa có.
func ensureDefaultSite(ctx context.Context, tx *sql.Tx, actor audit.Actor) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM sites WHERE is_default = 1`).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	// Đã có site trùng tên nhưng chưa đánh dấu → dùng luôn.
	err = tx.QueryRowContext(ctx, `SELECT id FROM sites WHERE name = ?`, DefaultSiteName).Scan(&id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE sites SET is_default = 1 WHERE id = ?`, id)
		return id, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO sites(name, voltage_v, is_default) VALUES (?, ?, 1)`, DefaultSiteName, defaultVoltage)
	if err != nil {
		return 0, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return 0, err
	}
	return id, audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "site", ObjectID: &id, Action: "Tạo site mặc định",
		New: map[string]any{"tên": DefaultSiteName},
	})
}

// ensureDefaultBuilding trả về id building mặc định (thuộc site mặc định), tạo nếu chưa có.
func ensureDefaultBuilding(ctx context.Context, tx *sql.Tx, actor audit.Actor) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM buildings WHERE is_default = 1`).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	siteID, err := ensureDefaultSite(ctx, tx, actor)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM buildings WHERE site_id = ? AND name = ?`, siteID, DefaultBuildingName).Scan(&id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE buildings SET is_default = 1 WHERE id = ?`, id)
		return id, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buildings(site_id, name, is_default) VALUES (?, ?, 1)`, siteID, DefaultBuildingName)
	if err != nil {
		return 0, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return 0, err
	}
	return id, audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "building", ObjectID: &id, Action: "Tạo building mặc định",
		New: map[string]any{"tên": DefaultBuildingName},
	})
}

// CreateSite thêm site mới (điện áp bỏ trống = 230 V). Trả về id.
func CreateSite(ctx context.Context, d *db.DB, actor audit.Actor, req SiteUpdate) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createSite(ctx, tx, actor, req); return err })
	return id, err
}

func createSite(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SiteUpdate) (int64, error) {
	name, err := cleanName(req.Name, "site")
	if err != nil {
		return 0, err
	}
	if req.VoltageV == 0 {
		req.VoltageV = defaultVoltage
	}
	if err := checkVoltage(req.VoltageV); err != nil {
		return 0, err
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sites WHERE name = ?`, name).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, ruleErr("Đã có site tên %q", name)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO sites(name, voltage_v) VALUES (?, ?)`, name, req.VoltageV)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "site", ObjectID: &id, Action: "Thêm site",
		New: map[string]any{"tên": name, "điện áp (V)": req.VoltageV},
	}); err != nil {
		return 0, err
	}
	return id, nil
}

type idName struct {
	id   int64
	name string
}

func queryIDNames(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]idName, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []idName
	for rows.Next() {
		var x idName
		if err := rows.Scan(&x.id, &x.name); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// DeleteSite xóa site. Building của site chuyển sang site mặc định "Chưa rõ".
// Site mặc định không xóa được; chặn nếu site mặc định đã có building trùng tên.
func DeleteSite(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var name string
	var voltage float64
	var isDefault bool
	err = tx.QueryRowContext(ctx, `SELECT name, voltage_v, is_default FROM sites WHERE id = ?`, id).Scan(&name, &voltage, &isDefault)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if isDefault {
		return ruleErr("Site %q là site mặc định, không xóa được", name)
	}
	if err := clustersAt(ctx, tx, "site_id", id, "Site "+name); err != nil {
		return err
	}

	blds, err := queryIDNames(ctx, tx, `SELECT id, name FROM buildings WHERE site_id = ? ORDER BY name`, id)
	if err != nil {
		return err
	}
	moved := []string{}
	if len(blds) > 0 {
		defID, err := ensureDefaultSite(ctx, tx, actor)
		if err != nil {
			return err
		}
		var defName string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM sites WHERE id = ?`, defID).Scan(&defName); err != nil {
			return err
		}
		var clash []string
		for _, b := range blds {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM buildings WHERE site_id = ? AND name = ?`, defID, b.name).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				clash = append(clash, b.name)
			}
		}
		if len(clash) > 0 {
			return ruleErr("Site %q đã có building trùng tên: %s. Hãy đổi tên building trước khi xóa site", defName, strings.Join(clash, ", "))
		}
		for _, b := range blds {
			if _, err := tx.ExecContext(ctx, `UPDATE buildings SET site_id = ? WHERE id = ?`, defID, b.id); err != nil {
				return err
			}
			bid := b.id
			if err := audit.Record(ctx, tx, audit.Entry{
				Actor: actor, ObjectType: "building", ObjectID: &bid, Action: "Chuyển site (do xóa site)",
				Old: map[string]any{"site": name}, New: map[string]any{"site": defName},
			}); err != nil {
				return err
			}
			moved = append(moved, b.name)
		}
	}

	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, id); err != nil {
		return err
	}
	old := map[string]any{"tên": name, "điện áp (V)": voltage}
	if len(moved) > 0 {
		old["building chuyển sang Chưa rõ"] = moved
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "site", ObjectID: &id, Action: "Xóa site", Old: old,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// BuildingCreate là dữ liệu thêm building.
type BuildingCreate struct {
	SiteID      int64   `json:"siteId"`
	Name        string  `json:"name"`
	Address     *string `json:"address"`
	Description *string `json:"description"`
}

// CreateBuilding thêm building vào một site. Trả về id.
func CreateBuilding(ctx context.Context, d *db.DB, actor audit.Actor, req BuildingCreate) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createBuilding(ctx, tx, actor, req); return err })
	return id, err
}

func createBuilding(ctx context.Context, tx *sql.Tx, actor audit.Actor, req BuildingCreate) (int64, error) {
	name, err := cleanName(req.Name, "building")
	if err != nil {
		return 0, err
	}
	address, description, err := cleanBuildingInfo(req.Address, req.Description)
	if err != nil {
		return 0, err
	}
	var siteName string
	err = tx.QueryRowContext(ctx, `SELECT name FROM sites WHERE id = ?`, req.SiteID).Scan(&siteName)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ruleErr("Site không tồn tại")
	}
	if err != nil {
		return 0, err
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM buildings WHERE site_id = ? AND name = ?`, req.SiteID, name).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, ruleErr("Site này đã có building tên %q", name)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buildings(site_id, name, address, description) VALUES (?, ?, ?, ?)`,
		req.SiteID, name, address, description)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "building", ObjectID: &id, Action: "Thêm building",
		New: buildingSnapshot(name, siteName, address, description),
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteBuilding xóa building. DC/Hall của building chuyển sang building mặc định "Chưa rõ".
// Building mặc định không xóa được.
func DeleteBuilding(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var name, siteName string
	var isDefault bool
	err = tx.QueryRowContext(ctx, `
SELECT b.name, s.name, b.is_default FROM buildings b JOIN sites s ON s.id = b.site_id WHERE b.id = ?`, id).
		Scan(&name, &siteName, &isDefault)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if isDefault {
		return ruleErr("Building %q là building mặc định, không xóa được", name)
	}
	if err := clustersAt(ctx, tx, "building_id", id, "Building "+name); err != nil {
		return err
	}

	rooms, err := queryIDNames(ctx, tx, `SELECT id, code FROM rooms WHERE building_id = ? ORDER BY code`, id)
	if err != nil {
		return err
	}
	moved := []string{}
	if len(rooms) > 0 {
		defID, err := ensureDefaultBuilding(ctx, tx, actor)
		if err != nil {
			return err
		}
		var defName string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM buildings WHERE id = ?`, defID).Scan(&defName); err != nil {
			return err
		}
		for _, r := range rooms {
			if _, err := tx.ExecContext(ctx, `UPDATE rooms SET building_id = ? WHERE id = ?`, defID, r.id); err != nil {
				return err
			}
			rid := r.id
			if err := audit.Record(ctx, tx, audit.Entry{
				Actor: actor, ObjectType: "room", ObjectID: &rid, Action: "Chuyển building (do xóa building)",
				Old: map[string]any{"building": name}, New: map[string]any{"building": defName},
			}); err != nil {
				return err
			}
			moved = append(moved, r.name)
		}
	}

	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM buildings WHERE id = ?`, id); err != nil {
		return err
	}
	old := map[string]any{"tên": name, "site": siteName}
	if len(moved) > 0 {
		old["DC/Hall chuyển sang Chưa rõ"] = moved
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "building", ObjectID: &id, Action: "Xóa building", Old: old,
	}); err != nil {
		return err
	}
	return tx.Commit()
}
