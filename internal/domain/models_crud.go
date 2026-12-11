package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// CreateServerModel thêm model server mới (port đều là port mới). Trả về id.
func CreateServerModel(ctx context.Context, d *db.DB, actor audit.Actor, req ServerModelUpdate) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createServerModel(ctx, tx, actor, req); return err })
	return id, err
}

func createServerModel(ctx context.Context, tx *sql.Tx, actor audit.Actor, req ServerModelUpdate) (int64, error) {
	req.Ports = append([]ModelPort(nil), req.Ports...)
	for i := range req.Ports {
		req.Ports[i].ID = 0
	}
	if err := validateServerModel(&req); err != nil {
		return 0, err
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM server_models WHERE name = ?`, req.Name).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, ruleErr("Đã có model tên %q", req.Name)
	}
	if err := checkPortTypes(ctx, tx, req.Ports, nil); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO server_models(name, description, color, u_height, psu_count, psu_watt, load_factor) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		req.Name, req.Description, req.Color, req.UHeight, req.PSUCount, req.PSUWatt, req.LoadFactor)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	ports := make([]string, 0, len(req.Ports))
	for _, p := range req.Ports {
		if _, err := tx.ExecContext(ctx, `INSERT INTO server_model_ports(model_id, name, kind, speed, port_type, color) VALUES (?, ?, ?, ?, ?, ?)`,
			id, p.Name, p.Kind, p.Speed, p.PortType, p.Color); err != nil {
			return 0, err
		}
		ports = append(ports, portLabel(p))
	}
	sort.Strings(ports)
	snap := modelSnapshot(req.Name, req.UHeight, req.PSUCount, req.PSUWatt, req.LoadFactor, ports)
	if req.Description != nil {
		snap["mô tả"] = *req.Description
	}
	if req.Color != nil {
		snap["màu"] = *req.Color
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server_model", ObjectID: &id, Action: "Thêm model server",
		New: snap,
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteServerModel xóa model server. Chặn nếu còn server (kể cả server thu hồi) dùng model.
func DeleteServerModel(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		name              string
		u                 int
		psu               *int
		watt, factor      *float64
		servers, nRetired int
	)
	err = tx.QueryRowContext(ctx, `
SELECT m.name, m.u_height, m.psu_count, m.psu_watt, m.load_factor,
       (SELECT count(*) FROM servers s WHERE s.model_id = m.id),
       (SELECT count(*) FROM servers s WHERE s.model_id = m.id
           AND (s.rack_id IS NULL OR coalesce(s.manual_status, '') = 'Thu hồi'))
  FROM server_models m WHERE m.id = ?`, id).Scan(&name, &u, &psu, &watt, &factor, &servers, &nRetired)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if servers > 0 {
		msg := fmt.Sprintf("Model %q còn %d server dùng", name, servers)
		if nRetired > 0 {
			msg += fmt.Sprintf(" (trong đó %d server thu hồi)", nRetired)
		}
		return ruleErr("%s. Hãy đổi model cho các server này trước khi xóa", msg)
	}
	ports, err := queryIDNames(ctx, tx, `SELECT id, name || ' ' || kind || ' ' || speed FROM server_model_ports WHERE model_id = ? ORDER BY name`, id)
	if err != nil {
		return err
	}
	portNames := make([]string, 0, len(ports))
	for _, p := range ports {
		portNames = append(portNames, p.name)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM server_model_ports WHERE model_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM server_models WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server_model", ObjectID: &id, Action: "Xóa model server",
		Old: modelSnapshot(name, u, psu, watt, factor, portNames),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// SwitchModelCreate là dữ liệu thêm model switch.
type SwitchModelCreate struct {
	Name        string  `json:"name"`
	PortType    *string `json:"portType"`
	Color       *string `json:"color"`
	PortRows    int     `json:"portRows"` // 0 = mặc định 2
	Ports       int     `json:"ports"`
	MemberCount int     `json:"memberCount"`
	UHeight     int     `json:"uHeight"`
}

const maxMembers = 8

// CreateSwitchModel thêm model switch mới. Trả về id.
func CreateSwitchModel(ctx context.Context, d *db.DB, actor audit.Actor, req SwitchModelCreate) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createSwitchModel(ctx, tx, actor, req); return err })
	return id, err
}

func createSwitchModel(ctx context.Context, tx *sql.Tx, actor audit.Actor, req SwitchModelCreate) (int64, error) {
	upd := SwitchModelUpdate{Name: req.Name, PortType: req.PortType, Color: req.Color, PortRows: req.PortRows, Ports: req.Ports, UHeight: req.UHeight}
	if err := validateSwitchModel(&upd); err != nil {
		return 0, err
	}
	if req.MemberCount < 1 || req.MemberCount > maxMembers {
		return 0, ruleErr("Số member phải từ 1 đến %d", maxMembers)
	}
	var dup int
	var err error
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM switch_models WHERE name = ?`, upd.Name).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, ruleErr("Đã có model tên %q", upd.Name)
	}
	if upd.PortType, err = samePortType(ctx, tx, upd.PortType, 0); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO switch_models(name, port_type, color, port_rows, ports, member_count, u_height) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		upd.Name, upd.PortType, upd.Color, upd.PortRows, upd.Ports, req.MemberCount, upd.UHeight)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	snap := switchModelSnapshot(upd.Name, upd.PortType, upd.PortRows, upd.Ports, upd.UHeight)
	snap["member"] = req.MemberCount
	if upd.Color != nil {
		snap["màu"] = *upd.Color
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch_model", ObjectID: &id, Action: "Thêm model switch",
		New: snap,
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteSwitchModel xóa model switch. Chặn nếu còn switch dùng model.
func DeleteSwitchModel(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	var ports, members, u, used int
	err = tx.QueryRowContext(ctx, `
SELECT name, ports, member_count, u_height, (SELECT count(*) FROM switches s WHERE s.model_id = m.id)
  FROM switch_models m WHERE id = ?`, id).Scan(&name, &ports, &members, &u, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if used > 0 {
		return ruleErr("Model %q còn %d switch dùng. Hãy đổi model cho các switch này trước khi xóa", name, used)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM switch_models WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch_model", ObjectID: &id, Action: "Xóa model switch",
		Old: map[string]any{"tên": name, "port mỗi member": ports, "member": members, "U": u},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
