package domain

import (
	"context"
	"database/sql"

	"github.com/vphnguyen/servermngt/internal/db"
)

// inTx chạy fn trong một transaction ghi: fn lỗi → rollback, không lỗi → commit.
// Các hàm ghi tách phần thân thành bản nhận *sql.Tx để import Excel gọi lại nhiều lần trong cùng một transaction.
func inTx(ctx context.Context, d *db.DB, fn func(tx *sql.Tx) error) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
