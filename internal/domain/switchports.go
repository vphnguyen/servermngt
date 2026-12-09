package domain

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// PortUnusableRequest đặt / bỏ trạng thái "không dùng" của một lỗ switch.
type PortUnusableRequest struct {
	Unusable bool   `json:"unusable"`
	Reason   string `json:"reason"`
}

// SetPortUnusable: "Không dùng" chỉ đặt cho lỗ trống (quy tắc 9). Ghi lịch sử trên switch.
func SetPortUnusable(ctx context.Context, d *db.DB, actor audit.Actor, switchID, portID int64, req PortUnusableRequest) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return setPortUnusable(ctx, tx, actor, switchID, portID, req) })
}

func setPortUnusable(ctx context.Context, tx *sql.Tx, actor audit.Actor, switchID, portID int64, req PortUnusableRequest) error {
	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) > 200 {
		return ruleErr("Lý do tối đa 200 ký tự")
	}
	var err error
	var (
		member, portNo int
		unusable       bool
		oldReason      sql.NullString
		swName         string
		serial         sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
SELECT m.member_no, p.port_no, p.unusable, p.unusable_reason, sw.name, s.serial
  FROM switch_ports p
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
  LEFT JOIN connections c ON c.switch_port_id = p.id
  LEFT JOIN servers s ON s.id = c.server_id
 WHERE p.id = ? AND m.switch_id = ?`, portID, switchID).Scan(&member, &portNo, &unusable, &oldReason, &swName, &serial)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	name := SwitchPortName(member, portNo)
	if req.Unusable && serial.Valid {
		return ruleErr("Lỗ %s đang cắm dây của server %s: chỉ đặt \"Không dùng\" cho lỗ trống", name, serial.String)
	}
	if req.Unusable == unusable && reason == oldReason.String {
		return nil
	}
	var r any
	if req.Unusable && reason != "" {
		r = reason
	}
	if _, err := tx.ExecContext(ctx, `UPDATE switch_ports SET unusable = ?, unusable_reason = ? WHERE id = ?`, req.Unusable, r, portID); err != nil {
		return err
	}
	status := func(u bool, why string) map[string]any {
		m := map[string]any{"lỗ": name, "trạng thái": "Trống"}
		if u {
			m["trạng thái"] = "Không dùng"
			if why != "" {
				m["lý do"] = why
			}
		}
		return m
	}
	action := "Bỏ đánh dấu không dùng"
	if req.Unusable {
		action = "Đánh dấu lỗ không dùng"
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "switch", ObjectID: &switchID, Action: action,
		Old: status(unusable, oldReason.String), New: status(req.Unusable, reason),
	}); err != nil {
		return err
	}
	return nil
}
