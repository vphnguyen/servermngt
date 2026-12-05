package domain

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// DefaultAppName là tên hệ thống khi chưa đổi.
const DefaultAppName = "ServerMNGT"

const (
	keyAppName    = "app_name"
	maxAppNameLen = 40
)

// GetAppName trả về tên hệ thống (thanh trên cùng, trang đăng nhập, tiêu đề tab trình duyệt).
func GetAppName(ctx context.Context, q *sql.DB) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyAppName).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(name) == "") {
		return DefaultAppName, nil
	}
	return name, err
}

// SetAppName đổi tên hệ thống (role Quản trị, kiểm ở API). Rỗng = về tên mặc định. Ghi history.
func SetAppName(ctx context.Context, d *db.DB, actor audit.Actor, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = DefaultAppName
	}
	if utf8.RuneCountInString(name) > maxAppNameLen {
		return "", ruleErr("Tên hệ thống dài quá %d ký tự", maxAppNameLen)
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	old := DefaultAppName
	if err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyAppName).Scan(&old); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if old == name {
		return name, nil
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO app_settings(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyAppName, name); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "settings", Action: "Đổi tên hệ thống",
		Old: map[string]any{"tên": old}, New: map[string]any{"tên": name},
	}); err != nil {
		return "", err
	}
	return name, tx.Commit()
}
