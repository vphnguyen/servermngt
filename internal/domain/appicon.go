package domain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

const (
	keyAppIcon = "app_icon"
	// MaxAppIconBytes: icon nhỏ (favicon/logo); body JSON của API giới hạn 64 KB, base64 nở thêm 1/3.
	MaxAppIconBytes = 40 << 10
)

// Kiểu ảnh cho phép làm icon.
var appIconTypes = map[string]bool{
	"image/png":                true,
	"image/svg+xml":            true,
	"image/x-icon":             true,
	"image/vnd.microsoft.icon": true,
	"image/jpeg":               true,
	"image/webp":               true,
	"image/gif":                true,
}

// AppIcon là icon tùy chỉnh (tab trình duyệt, thanh trên cùng, trang đăng nhập).
type AppIcon struct {
	Type string
	Data []byte
}

// Tag là mã ngắn theo nội dung, dùng làm ?v= để trình duyệt tải lại khi đổi icon.
func (ic AppIcon) Tag() string {
	h := sha256.Sum256(ic.Data)
	return hex.EncodeToString(h[:6])
}

// GetAppIcon trả về icon tùy chỉnh; ok=false khi đang dùng icon mặc định.
func GetAppIcon(ctx context.Context, q *sql.DB) (AppIcon, bool, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyAppIcon).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && v == "") {
		return AppIcon{}, false, nil
	}
	if err != nil {
		return AppIcon{}, false, err
	}
	ic, err := parseIconDataURL(v)
	if err != nil {
		return AppIcon{}, false, nil // dữ liệu hỏng: coi như mặc định
	}
	return ic, true, nil
}

// parseIconDataURL đọc "data:image/png;base64,...." và kiểm kiểu + kích thước.
func parseIconDataURL(s string) (AppIcon, error) {
	rest, ok := strings.CutPrefix(s, "data:")
	if !ok {
		return AppIcon{}, ruleErr("Icon phải là ảnh (data URL)")
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return AppIcon{}, ruleErr("Icon phải là ảnh (data URL base64)")
	}
	typ := strings.ToLower(strings.TrimSuffix(meta, ";base64"))
	if i := strings.IndexByte(typ, ';'); i >= 0 {
		typ = typ[:i]
	}
	if !appIconTypes[typ] {
		return AppIcon{}, ruleErr("Icon chỉ nhận PNG, SVG, ICO, JPEG, WebP, GIF (nhận được %q)", typ)
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 {
		return AppIcon{}, ruleErr("Không đọc được nội dung ảnh")
	}
	if len(data) > MaxAppIconBytes {
		return AppIcon{}, ruleErr("Icon lớn quá %d KB (tối đa %d KB)", (len(data)+1023)>>10, MaxAppIconBytes>>10)
	}
	if typ == "image/svg+xml" {
		if !bytes.Contains(bytes.ToLower(data[:min(len(data), 1024)]), []byte("<svg")) {
			return AppIcon{}, ruleErr("File SVG không hợp lệ")
		}
	} else if typ != "image/x-icon" && typ != "image/vnd.microsoft.icon" {
		if got := http.DetectContentType(data); got != typ {
			return AppIcon{}, ruleErr("Nội dung ảnh không khớp kiểu %s", typ)
		}
	}
	return AppIcon{Type: typ, Data: data}, nil
}

func iconDesc(ic AppIcon, ok bool) string {
	if !ok {
		return "mặc định"
	}
	return fmt.Sprintf("tùy chỉnh (%s, %.1f KB, %s)", ic.Type, float64(len(ic.Data))/1024, ic.Tag())
}

// SetAppIcon đổi icon (role Quản trị, kiểm ở API). Rỗng = về icon mặc định. Ghi history.
// Trả về tag của icon mới ("" = mặc định).
func SetAppIcon(ctx context.Context, d *db.DB, actor audit.Actor, dataURL string) (string, error) {
	dataURL = strings.TrimSpace(dataURL)
	var ic AppIcon
	custom := dataURL != ""
	if custom {
		var err error
		if ic, err = parseIconDataURL(dataURL); err != nil {
			return "", err
		}
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var oldV string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyAppIcon).Scan(&oldV); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	old, oldErr := parseIconDataURL(oldV)
	oldOK := oldV != "" && oldErr == nil
	tag := ""
	if custom {
		tag = ic.Tag()
	}
	if oldOK == custom && (!custom || bytes.Equal(old.Data, ic.Data) && old.Type == ic.Type) {
		return tag, nil
	}
	if custom {
		_, err = tx.ExecContext(ctx, `
INSERT INTO app_settings(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyAppIcon, dataURL)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, keyAppIcon)
	}
	if err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "settings", Action: "Đổi icon hệ thống",
		Old: map[string]any{"icon": iconDesc(old, oldOK)}, New: map[string]any{"icon": iconDesc(ic, custom)},
	}); err != nil {
		return "", err
	}
	return tag, tx.Commit()
}
