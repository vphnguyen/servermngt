// Package audit ghi bảng history cho MỌI thao tác ghi.
//
// Record nhận *sql.Tx (không nhận *sql.DB) để bắt buộc lịch sử được ghi
// trong cùng transaction với thay đổi dữ liệu (quy tắc 12).
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Actor là người thực hiện thao tác.
type Actor struct {
	UserID *int64 // nil khi là hệ thống/CLI
	Name   string // username, hoặc "cli", "import"...
}

// Entry là một dòng lịch sử: ai, đối tượng nào, làm gì, cũ → mới.
type Entry struct {
	Actor      Actor
	ObjectType string
	ObjectID   *int64
	Action     string
	Old, New   any // nil, string, hoặc giá trị bất kỳ (lưu dạng JSON)
}

// Record ghi một dòng vào history trong transaction tx.
func Record(ctx context.Context, tx *sql.Tx, e Entry) error {
	if e.Actor.Name == "" || e.ObjectType == "" || e.Action == "" {
		return errors.New("audit: thiếu actor, object_type hoặc action")
	}
	oldV, err := encode(e.Old)
	if err != nil {
		return err
	}
	newV, err := encode(e.New)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO history(user_id, actor, object_type, object_id, action, old_value, new_value)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.Actor.UserID, e.Actor.Name, e.ObjectType, e.ObjectID, e.Action, oldV, newV)
	return err
}

func encode(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		return x, nil
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
}
