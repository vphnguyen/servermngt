// Package backup: sao lưu file SQLite lên S3 (MinIO), liệt kê, tải về, restore từng bản, lịch tự động.
//
// Cấu hình lưu trong bảng app_settings (sửa ở Settings → Backup, chỉ Quản trị). Biến môi trường
// SERVERMNGT_S3_* (ví dụ từ Secret K8s) nếu có thì được ưu tiên và không sửa được trên web.
// Secret key không bao giờ trả về giao diện.
package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

const (
	keyConfig  = "backup.config"
	keyLast    = "backup.last"     // kết quả lần backup gần nhất
	keyLastDay = "backup.last_day" // ngày (giờ máy chủ) đã chạy backup tự động
)

// Config là cấu hình kết nối S3 và lịch backup.
type Config struct {
	Endpoint  string `json:"endpoint"` // host:port, ví dụ minio.local:9000 (không có http://)
	UseSSL    bool   `json:"useSSL"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"` // thư mục trong bucket, ví dụ servermngt/
	Region    string `json:"region"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey,omitempty"`

	ScheduleEnabled bool   `json:"scheduleEnabled"`
	ScheduleTime    string `json:"scheduleTime"` // HH:MM theo giờ máy chủ
	Retention       int    `json:"retention"`    // số bản backup tự động giữ lại (0 = không xóa)
}

// Defaults: lịch 02:00 hằng ngày, giữ 30 bản tự động.
func defaults() Config {
	return Config{Prefix: "servermngt/", ScheduleTime: "02:00", Retention: 30}
}

// envVars: trường → biến môi trường ghi đè.
var envVars = []struct {
	field string
	name  string
}{
	{"endpoint", "SERVERMNGT_S3_ENDPOINT"},
	{"useSSL", "SERVERMNGT_S3_USE_SSL"},
	{"bucket", "SERVERMNGT_S3_BUCKET"},
	{"prefix", "SERVERMNGT_S3_PREFIX"},
	{"region", "SERVERMNGT_S3_REGION"},
	{"accessKey", "SERVERMNGT_S3_ACCESS_KEY"},
	{"secretKey", "SERVERMNGT_S3_SECRET_KEY"},
}

// ConfigView là cấu hình trả cho giao diện: không có secret key.
type ConfigView struct {
	Config
	HasSecret bool     `json:"hasSecret"`
	FromEnv   []string `json:"fromEnv"`  // các trường đang lấy từ biến môi trường (không sửa được trên web)
	Timezone  string   `json:"timezone"` // múi giờ máy chủ, ví dụ "UTC+07:00"
	Ready     bool     `json:"ready"`    // đã đủ thông tin kết nối
}

func applyEnv(c *Config) []string {
	var from []string
	for _, e := range envVars {
		v, ok := os.LookupEnv(e.name)
		if !ok || v == "" {
			continue
		}
		from = append(from, e.field)
		switch e.field {
		case "endpoint":
			c.Endpoint = v
		case "useSSL":
			c.UseSSL = v == "1" || strings.EqualFold(v, "true")
		case "bucket":
			c.Bucket = v
		case "prefix":
			c.Prefix = v
		case "region":
			c.Region = v
		case "accessKey":
			c.AccessKey = v
		case "secretKey":
			c.SecretKey = v
		}
	}
	return from
}

// LoadConfig đọc cấu hình (DB + biến môi trường). q là R hoặc W.
func LoadConfig(ctx context.Context, q *sql.DB) (Config, []string, error) {
	c := defaults()
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyConfig).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return c, nil, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return c, nil, fmt.Errorf("cấu hình backup hỏng: %w", err)
		}
	}
	from := applyEnv(&c)
	return c, from, nil
}

func (c Config) ready() bool {
	return c.Endpoint != "" && c.Bucket != "" && c.AccessKey != "" && c.SecretKey != ""
}

// View bỏ secret key.
func View(c Config, fromEnv []string) ConfigView {
	v := ConfigView{Config: c, HasSecret: c.SecretKey != "", FromEnv: fromEnv, Ready: c.ready()}
	v.SecretKey = ""
	if v.FromEnv == nil {
		v.FromEnv = []string{}
	}
	_, off := time.Now().Zone()
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	v.Timezone = fmt.Sprintf("UTC%s%02d:%02d", sign, off/3600, off%3600/60)
	return v
}

// ConfigUpdate là dữ liệu sửa cấu hình. SecretKey rỗng = giữ secret cũ.
type ConfigUpdate struct {
	Config
	ClearSecret bool `json:"clearSecret"`
}

var (
	reEndpoint = regexp.MustCompile(`^[A-Za-z0-9.\-]+(:\d{1,5})?$`)
	reBucket   = regexp.MustCompile(`^[a-z0-9][a-z0-9.\-]{1,61}[a-z0-9]$`)
	reTime     = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// RuleError: dữ liệu nhập sai / thao tác không hợp lệ; Error() hiển thị cho người dùng.
type RuleError struct{ Msg string }

func (e *RuleError) Error() string { return e.Msg }

func ruleErr(format string, a ...any) error { return &RuleError{Msg: fmt.Sprintf(format, a...)} }

func (u *ConfigUpdate) normalize() error {
	u.Endpoint = strings.TrimSpace(u.Endpoint)
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(strings.ToLower(u.Endpoint), p) {
			u.UseSSL = p == "https://"
			u.Endpoint = u.Endpoint[len(p):]
		}
	}
	u.Endpoint = strings.TrimRight(u.Endpoint, "/")
	u.Bucket = strings.TrimSpace(u.Bucket)
	u.Region = strings.TrimSpace(u.Region)
	u.AccessKey = strings.TrimSpace(u.AccessKey)
	u.Prefix = strings.Trim(strings.TrimSpace(u.Prefix), "/")
	if u.Prefix != "" {
		u.Prefix += "/"
	}
	u.ScheduleTime = strings.TrimSpace(u.ScheduleTime)
	if u.Endpoint != "" && !reEndpoint.MatchString(u.Endpoint) {
		return ruleErr("Endpoint không hợp lệ: nhập dạng host:port, ví dụ minio.noi-bo:9000")
	}
	if u.Bucket != "" && !reBucket.MatchString(u.Bucket) {
		return ruleErr("Tên bucket không hợp lệ (3–63 ký tự: chữ thường, số, dấu chấm, gạch ngang)")
	}
	if !reTime.MatchString(u.ScheduleTime) {
		return ruleErr("Giờ chạy phải dạng HH:MM, ví dụ 02:00")
	}
	if u.Retention < 0 || u.Retention > 3650 {
		return ruleErr("Số bản giữ lại phải từ 0 đến 3650")
	}
	return nil
}

// SaveConfig lưu cấu hình và ghi lịch sử (không ghi secret). Trường lấy từ env vẫn lưu nhưng không có hiệu lực.
func SaveConfig(ctx context.Context, d *db.DB, actor audit.Actor, u ConfigUpdate) (ConfigView, error) {
	if err := u.normalize(); err != nil {
		return ConfigView{}, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return ConfigView{}, err
	}
	defer tx.Rollback()

	old := defaults()
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyConfig).Scan(&raw); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ConfigView{}, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &old)
	}
	next := u.Config
	switch {
	case u.ClearSecret:
		next.SecretKey = ""
	case next.SecretKey == "":
		next.SecretKey = old.SecretKey
	}
	b, err := json.Marshal(next)
	if err != nil {
		return ConfigView{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyConfig, string(b)); err != nil {
		return ConfigView{}, err
	}
	oldV, newV := redact(old), redact(next)
	if u.SecretKey != "" || u.ClearSecret {
		newV["secretKey"] = "(đã đổi)"
		if u.ClearSecret {
			newV["secretKey"] = "(đã xóa)"
		}
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "backup", Action: "Sửa cấu hình backup", Old: oldV, New: newV}); err != nil {
		return ConfigView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConfigView{}, err
	}
	eff := next
	from := applyEnv(&eff)
	return View(eff, from), nil
}

func redact(c Config) map[string]any {
	return map[string]any{
		"endpoint": c.Endpoint, "useSSL": c.UseSSL, "bucket": c.Bucket, "prefix": c.Prefix, "region": c.Region,
		"accessKey": c.AccessKey, "lịch": c.ScheduleEnabled, "giờ": c.ScheduleTime, "giữ lại": strconv.Itoa(c.Retention) + " bản",
	}
}

// LastResult là kết quả lần backup gần nhất (thành công hoặc lỗi).
type LastResult struct {
	At    string `json:"at"` // RFC3339 UTC
	Kind  string `json:"kind"`
	OK    bool   `json:"ok"`
	Key   string `json:"key,omitempty"`
	Error string `json:"error,omitempty"`
}

func saveSetting(ctx context.Context, q *sql.DB, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO app_settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

func loadSetting(ctx context.Context, q *sql.DB, key string, v any) (bool, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}
