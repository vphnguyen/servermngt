// Package ping kiểm tra mạng của server: định kỳ ping mọi IP data của server đang lắp,
// giữ kết quả trong bộ nhớ (chạy 1 replica) để hiện chấm Network ở danh sách / chi tiết server.
package ping

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

const keyConfig = "ping_config"

// Config là cấu hình ping, sửa ở Settings → Ping (chỉ Quản trị).
type Config struct {
	Enabled     bool `json:"enabled"`
	IntervalSec int  `json:"intervalSec"` // chu kỳ giữa hai lượt ping
	Count       int  `json:"count"`       // số gói mỗi IP (như ping -c)
	TimeoutMs   int  `json:"timeoutMs"`   // chờ trả lời mỗi gói
}

// DefaultConfig: tắt, 60 giây, -c 2, chờ 1000 ms.
func DefaultConfig() Config {
	return Config{Enabled: false, IntervalSec: 60, Count: 2, TimeoutMs: 1000}
}

// RuleError là lỗi nhập liệu hiển thị thẳng cho người dùng.
type RuleError struct{ Msg string }

func (e *RuleError) Error() string { return e.Msg }

// Validate kiểm giới hạn cấu hình.
func (c Config) Validate() error {
	switch {
	case c.IntervalSec < 10 || c.IntervalSec > 86400:
		return &RuleError{"Chu kỳ ping phải từ 10 đến 86400 giây"}
	case c.Count < 1 || c.Count > 10:
		return &RuleError{"Số gói ping (-c) phải từ 1 đến 10"}
	case c.TimeoutMs < 100 || c.TimeoutMs > 10000:
		return &RuleError{"Thời gian chờ phải từ 100 đến 10000 ms"}
	}
	return nil
}

// LoadConfig đọc cấu hình; chưa lưu thì trả mặc định.
func LoadConfig(ctx context.Context, q *sql.DB) (Config, error) {
	cfg := DefaultConfig()
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyConfig).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return DefaultConfig(), nil
	}
	return cfg, nil
}

// SaveConfig lưu cấu hình và ghi history trong cùng transaction.
func SaveConfig(ctx context.Context, d *db.DB, actor audit.Actor, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	old, err := LoadConfig(ctx, d.W)
	if err != nil {
		return err
	}
	if old == cfg {
		return nil
	}
	b, _ := json.Marshal(cfg)
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyConfig, string(b)); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "settings", Action: "Sửa cấu hình ping",
		Old: snapshot(old), New: snapshot(cfg),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func snapshot(c Config) map[string]string {
	on := "tắt"
	if c.Enabled {
		on = "bật"
	}
	return map[string]string{
		"ping":   on,
		"chu kỳ": fmt.Sprintf("%d giây", c.IntervalSec),
		"-c":     fmt.Sprint(c.Count),
		"chờ":    fmt.Sprintf("%d ms", c.TimeoutMs),
	}
}
