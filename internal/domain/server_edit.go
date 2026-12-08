package domain

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// RenameServer đổi serial của server (role Vận hành): chặn trống, quá dài, trùng (không phân biệt hoa thường).
// Serial bắt đầu bằng TMP- là serial tạm. Ghi history trong cùng transaction.
func RenameServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64, serial string) error {
	serial = strings.TrimSpace(serial)
	if serial == "" {
		return ruleErr("Nhập serial (chưa có serial thật thì dùng serial tạm bắt đầu bằng TMP-)")
	}
	if len([]rune(serial)) > 100 {
		return ruleErr("Serial quá dài (tối đa 100 ký tự)")
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	err = tx.QueryRowContext(ctx, `SELECT serial FROM servers WHERE id = ?`, id).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == serial {
		return ruleErr("Serial không đổi")
	}
	var dup string
	err = tx.QueryRowContext(ctx, `SELECT serial FROM servers WHERE lower(serial) = lower(?) AND id <> ?`, serial, id).Scan(&dup)
	if err == nil {
		return ruleErr("Serial %s đã có trong hệ thống", dup)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	isTemp := strings.HasPrefix(strings.ToUpper(serial), "TMP-")
	if _, err := tx.ExecContext(ctx, `UPDATE servers SET serial = ?, serial_is_temp = ? WHERE id = ?`, serial, isTemp, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &id, Action: "Đổi serial",
		Old: map[string]any{"serial": old}, New: map[string]any{"serial": serial}}); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteServer xóa hẳn server (role Quản trị), dùng khi khai báo nhầm. Server không còn dùng thì nên Thu hồi (quy tắc 7).
// Ghi history danh sách IP + dây → xóa IP → gỡ dây (ON DELETE CASCADE) → xóa server, trong một transaction.
func DeleteServer(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var serial string
	var model sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT s.serial, m.name FROM servers s LEFT JOIN server_models m ON m.id = s.model_id WHERE s.id = ?`, id).
		Scan(&serial, &model)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	ips, err := queryStrings(ctx, tx, `SELECT address FROM ips WHERE server_id = ? ORDER BY address`, id)
	if err != nil {
		return err
	}
	cables, err := queryStrings(ctx, tx, `
SELECT mp.name || ' → ' || sw.name || ' ' || sm.member_no || '/0/' || p.port_no
  FROM connections c
  JOIN server_model_ports mp ON mp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members sm ON sm.id = p.member_id
  JOIN switches sw ON sw.id = sm.switch_id
 WHERE c.server_id = ? ORDER BY mp.name`, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ips WHERE server_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &id, Action: "Xóa server",
		Old: map[string]any{"serial": serial, "model": model.String, "IP": ips, "dây": cables}}); err != nil {
		return err
	}
	return tx.Commit()
}

func queryStrings(ctx context.Context, tx *sql.Tx, q string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	return out, closeRows(rows)
}
