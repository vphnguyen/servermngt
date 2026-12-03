package domain

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// DefaultRackLimitW là ngưỡng công suất mặc định của rack (W).
const DefaultRackLimitW = 4500

// MaxRackLimitW chặn số nhập nhầm (ví dụ gõ kW thành W thừa ba số 0).
const MaxRackLimitW = 100000

// SetRackPowerLimit ghi đè ngưỡng công suất (W) của một rack (Quản trị). limitW = 0 → về mặc định 4500W.
// Chỉ đổi ngưỡng; công suất đang dùng vẫn tính từ server (quy tắc 11).
func SetRackPowerLimit(ctx context.Context, d *db.DB, actor audit.Actor, rackID int64, limitW float64) error {
	if limitW == 0 {
		limitW = DefaultRackLimitW
	}
	if math.IsNaN(limitW) || limitW < 100 || limitW > MaxRackLimitW {
		return ruleErr("Ngưỡng công suất phải từ 100 đến %d W", MaxRackLimitW)
	}
	limitW = math.Round(limitW)
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old float64
	err = tx.QueryRowContext(ctx, `SELECT power_limit_w FROM racks WHERE id = ?`, rackID).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == limitW {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE racks SET power_limit_w = ? WHERE id = ?`, limitW, rackID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "rack", ObjectID: &rackID, Action: "Đổi ngưỡng công suất",
		Old: map[string]any{"ngưỡng W": old}, New: map[string]any{"ngưỡng W": limitW},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
