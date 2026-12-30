package domain

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// CableFaultRequest: đánh dấu / bỏ đánh dấu một dây là lỗi.
// Đánh dấu thì tự tạo mục "cần chuẩn hóa" (loại "Dây lỗi"), giao theo AssigneeID / AssignAll;
// bỏ đánh dấu thì mục đó được đánh dấu đã xử lý.
type CableFaultRequest struct {
	Faulty     bool   `json:"faulty"`
	Note       string `json:"note"`
	AssigneeID *int64 `json:"assigneeId"`
	AssignAll  bool   `json:"assignAll"`
}

// CableFaultKind là loại của mục cần chuẩn hóa tạo tự động khi đánh dấu dây lỗi.
const CableFaultKind = "Dây lỗi"

// SetCableFault đánh dấu / bỏ đánh dấu dây lỗi trên port modelPortID của server (role Vận hành).
// Ghi lịch sử server (và mục cần chuẩn hóa) trong cùng transaction. Trả về id mục cần chuẩn hóa vừa tạo (nếu có).
func SetCableFault(ctx context.Context, d *db.DB, actor audit.Actor, serverID, modelPortID int64, req CableFaultRequest) (issueID *int64, err error) {
	req.Note = strings.TrimSpace(req.Note)
	if len([]rune(req.Note)) > 1000 {
		return nil, ruleErr("Ghi chú tối đa 1000 ký tự")
	}
	err = inTx(ctx, d, func(tx *sql.Tx) error {
		srv, err := loadServerForWrite(ctx, tx, serverID)
		if err != nil {
			return err
		}
		var (
			connID          int64
			portName, speed string
			switchName      string
			member, portNo  int
			faultAt         sql.NullString
			faultIssue      sql.NullInt64
		)
		err = tx.QueryRowContext(ctx, `
SELECT c.id, tp.name, tp.speed, sw.name, m.member_no, p.port_no, c.fault_at, c.fault_issue_id
  FROM connections c
  JOIN server_model_ports tp ON tp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
 WHERE c.server_id = ? AND c.model_port_id = ?`, serverID, modelPortID).
			Scan(&connID, &portName, &speed, &switchName, &member, &portNo, &faultAt, &faultIssue)
		if errors.Is(err, sql.ErrNoRows) {
			return ruleErr("Port này chưa cắm dây")
		}
		if err != nil {
			return err
		}
		cable, err := cableLabel(ctx, tx, serverID, modelPortID)
		if err != nil {
			return err
		}
		sid := serverID

		if !req.Faulty {
			if !faultAt.Valid {
				return ruleErr("Dây %s chưa bị đánh dấu lỗi", cable)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE connections SET fault_at = NULL, fault_by = NULL, fault_note = NULL, fault_issue_id = NULL WHERE id = ?`, connID); err != nil {
				return err
			}
			if faultIssue.Valid {
				if err := resolveIssueTx(ctx, tx, actor, faultIssue.Int64, true); err != nil && !errors.Is(err, ErrNotFound) {
					return err
				}
			}
			return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &sid, Action: "Bỏ đánh dấu dây lỗi",
				Old: map[string]any{"dây lỗi": cable}})
		}

		if faultAt.Valid {
			return ruleErr("Dây %s đã được đánh dấu lỗi", cable)
		}
		in := IssueCreate{
			Kind:       CableFaultKind,
			Target:     cable,
			Detail:     "Server " + srv.Serial + ": " + req.Note,
			Todo:       "Kiểm tra / thay dây; xong thì bỏ đánh dấu lỗi ở trang server",
			AssigneeID: req.AssigneeID,
			AssignAll:  req.AssignAll,
		}
		if req.Note == "" {
			in.Detail = "Server " + srv.Serial + ": dây bị đánh dấu lỗi"
		}
		if err := in.normalize(); err != nil {
			return err
		}
		id, err := createIssueTx(ctx, tx, actor, in, "Tự tạo mục cần chuẩn hóa (dây lỗi)")
		if err != nil {
			return err
		}
		issueID = &id
		now := time.Now().UTC().Format("2006-01-02 15:04:05")
		if _, err := tx.ExecContext(ctx,
			`UPDATE connections SET fault_at = ?, fault_by = ?, fault_note = ?, fault_issue_id = ? WHERE id = ?`,
			now, actor.Name, nullStr(req.Note), id, connID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &sid, Action: "Đánh dấu dây lỗi",
			New: map[string]any{"dây lỗi": cable, "ghi chú": req.Note}})
	})
	if err != nil {
		return nil, err
	}
	return issueID, nil
}
