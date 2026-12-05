package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Loại backup (lưu trong metadata "kind").
const (
	KindAuto       = "auto"
	KindManual     = "manual"
	KindPreRestore = "pre-restore"
	KindCLI        = "cli"
)

// KeepLocalBeforeRestore: số file DB cũ (trước restore) giữ lại cạnh file DB.
const KeepLocalBeforeRestore = 3

// Service thực hiện backup/restore.
//
// Quy ước khóa: các hàm của Service KHÔNG tự gọi DB.Hold(). Người gọi (handler API, lịch tự động, CLI)
// giữ Hold() quanh Backup/List/Delete...; riêng Restore phải gọi khi KHÔNG giữ Hold() vì nó thay file DB.
type Service struct {
	DB         *db.DB
	Migrations fs.FS
	Log        *slog.Logger
	NewStore   func(Config) (Store, error) // mặc định NewMinioStore
	Now        func() time.Time

	busy sync.Mutex // mỗi lúc chỉ một backup/restore
}

// Info là một bản backup trên S3.
type Info struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	At     string `json:"at"` // RFC3339 UTC
	SHA256 string `json:"sha256"`
	Kind   string `json:"kind"`
	Actor  string `json:"actor"`
	Schema string `json:"schema"` // migration mới nhất trong bản backup
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (s *Service) store(ctx context.Context) (Config, Store, error) {
	cfg, _, err := LoadConfig(ctx, s.DB.R)
	if err != nil {
		return cfg, nil, err
	}
	newStore := s.NewStore
	if newStore == nil {
		newStore = NewMinioStore
	}
	st, err := newStore(cfg)
	return cfg, st, err
}

func (s *Service) lock() error {
	if !s.busy.TryLock() {
		return ruleErr("Đang có backup hoặc restore khác chạy, thử lại sau ít phút")
	}
	return nil
}

// Test kiểm tra kết nối và bucket với cấu hình đang lưu.
func (s *Service) Test(ctx context.Context) error {
	_, st, err := s.store(ctx)
	if err != nil {
		return err
	}
	return st.Check(ctx)
}

// Backup tạo bản sao nhất quán (VACUUM INTO), tính SHA-256, đẩy lên S3 kèm file .sha256.
func (s *Service) Backup(ctx context.Context, actor audit.Actor, kind string) (Info, error) {
	if err := s.lock(); err != nil {
		return Info{}, err
	}
	defer s.busy.Unlock()
	info, err := s.backup(ctx, actor, kind)
	last := LastResult{At: s.now().UTC().Format(time.RFC3339), Kind: kind, OK: err == nil, Key: info.Key}
	if err != nil {
		last.Error = err.Error()
	}
	if err2 := saveSetting(ctx, s.DB.W, keyLast, last); err2 != nil {
		s.log().Error("lưu kết quả backup", "err", err2)
	}
	return info, err
}

func (s *Service) backup(ctx context.Context, actor audit.Actor, kind string) (Info, error) {
	cfg, st, err := s.store(ctx)
	if err != nil {
		return Info{}, err
	}
	if err := st.Check(ctx); err != nil {
		return Info{}, err
	}
	now := s.now().UTC()
	tmp := filepath.Join(filepath.Dir(s.DB.Path), fmt.Sprintf(".backup-%d.db", now.UnixNano()))
	defer os.Remove(tmp)
	// VACUUM INTO: bản sao nhất quán kể cả khi đang có WAL (không copy file thô).
	if _, err := s.DB.R.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		return Info{}, fmt.Errorf("tạo bản sao DB: %w", err)
	}
	sum, size, err := fileSHA256(tmp)
	if err != nil {
		return Info{}, err
	}
	var schema string
	_ = s.DB.R.QueryRowContext(ctx, `SELECT coalesce(max(version), '') FROM schema_migrations`).Scan(&schema)

	name := fmt.Sprintf("servermngt-%s-%s.db", now.Format("20060102T150405Z"), kind)
	key := cfg.Prefix + name
	f, err := os.Open(tmp)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	meta := map[string]string{"sha256": sum, "kind": kind, "actor": url.QueryEscape(actor.Name), "schema": schema}
	if err := st.Put(ctx, key, f, size, meta); err != nil {
		return Info{}, err
	}
	// File checksum riêng, kiểm được bằng: sha256sum -c <tên>.sha256
	line := sum + "  " + name + "\n"
	if err := st.Put(ctx, key+".sha256", strings.NewReader(line), int64(len(line)), nil); err != nil {
		return Info{}, err
	}

	info := Info{Key: key, Name: name, Size: size, At: now.Format(time.RFC3339), SHA256: sum, Kind: kind, Actor: actor.Name, Schema: schema}
	if err := s.recordHistory(ctx, actor, "Backup lên S3", map[string]any{
		"file": key, "dung lượng": size, "sha256": sum, "loại": KindLabel(kind),
	}); err != nil {
		return info, err
	}
	s.log().Info("đã backup lên S3", "key", key, "size", size, "kind", kind)
	return info, nil
}

// Metadata S3 chỉ an toàn với ASCII: tên người dùng có dấu được mã hóa URL khi ghi, giải mã khi đọc.
func unescape(s string) string {
	if v, err := url.QueryUnescape(s); err == nil {
		return v
	}
	return s
}

// KindLabel là tên tiếng Việt của loại backup.
func KindLabel(kind string) string {
	switch kind {
	case KindAuto:
		return "Tự động"
	case KindManual:
		return "Thủ công"
	case KindPreRestore:
		return "Trước restore"
	case KindCLI:
		return "Dòng lệnh"
	}
	return kind
}

func (s *Service) recordHistory(ctx context.Context, actor audit.Actor, action string, newV any) error {
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Sau restore, người thao tác có thể không có trong DB vừa nạp: bỏ liên kết user_id, giữ tên.
	if actor.UserID != nil {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE id = ?`, *actor.UserID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			actor.UserID = nil
		}
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "backup", Action: action, New: newV}); err != nil {
		return err
	}
	return tx.Commit()
}

func fileSHA256(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// List trả về các bản backup (file .db dưới prefix), mới nhất trước.
func (s *Service) List(ctx context.Context) ([]Info, error) {
	cfg, st, err := s.store(ctx)
	if err != nil {
		return nil, err
	}
	objs, err := st.List(ctx, cfg.Prefix)
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, o := range objs {
		if !strings.HasSuffix(o.Key, ".db") {
			continue
		}
		full, err := st.Stat(ctx, o.Key)
		if err != nil {
			return nil, err
		}
		out = append(out, infoOf(full))
	}
	sort.Slice(out, func(a, b int) bool { return out[a].At > out[b].At })
	return out, nil
}

func infoOf(o Object) Info {
	return Info{
		Key: o.Key, Name: path.Base(o.Key), Size: o.Size, At: o.LastModified.UTC().Format(time.RFC3339),
		SHA256: o.Meta["sha256"], Kind: o.Meta["kind"], Actor: unescape(o.Meta["actor"]), Schema: o.Meta["schema"],
	}
}

func (s *Service) checkKey(cfg Config, key string) error {
	if !strings.HasPrefix(key, cfg.Prefix) || !strings.HasSuffix(key, ".db") || strings.Contains(key, "..") {
		return ruleErr("Tên bản backup không hợp lệ")
	}
	return nil
}

// Open mở một bản backup để tải về trình duyệt.
func (s *Service) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	cfg, st, err := s.store(ctx)
	if err != nil {
		return nil, Info{}, err
	}
	if err := s.checkKey(cfg, key); err != nil {
		return nil, Info{}, err
	}
	rc, obj, err := st.Get(ctx, key)
	if err != nil {
		return nil, Info{}, err
	}
	return rc, infoOf(obj), nil
}

// Delete xóa một bản backup (và file .sha256 đi kèm).
func (s *Service) Delete(ctx context.Context, actor audit.Actor, key string) error {
	cfg, st, err := s.store(ctx)
	if err != nil {
		return err
	}
	if err := s.checkKey(cfg, key); err != nil {
		return err
	}
	if _, err := st.Stat(ctx, key); err != nil {
		return err
	}
	if err := st.Delete(ctx, key); err != nil {
		return err
	}
	_ = st.Delete(ctx, key+".sha256")
	return s.recordHistory(ctx, actor, "Xóa bản backup", map[string]any{"file": key})
}

// applyRetention xóa các bản backup tự động cũ, giữ lại cfg.Retention bản mới nhất.
func (s *Service) applyRetention(ctx context.Context) (int, error) {
	cfg, st, err := s.store(ctx)
	if err != nil || cfg.Retention <= 0 {
		return 0, err
	}
	all, err := s.List(ctx)
	if err != nil {
		return 0, err
	}
	n, deleted := 0, 0
	for _, b := range all { // mới nhất trước
		if b.Kind != KindAuto {
			continue
		}
		n++
		if n <= cfg.Retention {
			continue
		}
		if err := st.Delete(ctx, b.Key); err != nil {
			return deleted, err
		}
		_ = st.Delete(ctx, b.Key+".sha256")
		deleted++
	}
	return deleted, nil
}

// RestoreResult cho biết đã restore gì và bản an toàn được giữ ở đâu.
type RestoreResult struct {
	Key           string   `json:"key"`
	PreRestoreKey string   `json:"preRestoreKey"` // bản backup DB hiện tại, tạo ngay trước khi restore
	KeptFile      string   `json:"keptFile"`      // file DB cũ giữ lại cạnh file DB
	Migrated      []string `json:"migrated"`      // migration áp thêm cho bản backup cũ
}

// Restore thay DB bằng một bản backup: tải về → kiểm SHA-256 → integrity_check → kiểm migration
// → backup DB hiện tại lên S3 → thay file → chạy migration còn thiếu → ghi lịch sử.
// Phải gọi khi KHÔNG giữ DB.Hold().
func (s *Service) Restore(ctx context.Context, actor audit.Actor, key string) (RestoreResult, error) {
	if err := s.lock(); err != nil {
		return RestoreResult{}, err
	}
	defer s.busy.Unlock()

	cfg, st, err := s.store(ctx)
	if err != nil {
		return RestoreResult{}, err
	}
	if err := s.checkKey(cfg, key); err != nil {
		return RestoreResult{}, err
	}
	rc, obj, err := st.Get(ctx, key)
	if err != nil {
		return RestoreResult{}, err
	}
	tmp := filepath.Join(filepath.Dir(s.DB.Path), fmt.Sprintf(".restore-%d.db", s.now().UnixNano()))
	defer os.Remove(tmp) // sau Replace thành công, tmp đã được đổi tên nên Remove không làm gì
	sum, err := download(rc, tmp)
	if err != nil {
		return RestoreResult{}, err
	}
	want := obj.Meta["sha256"]
	if want == "" {
		want = s.sidecarChecksum(ctx, st, key)
	}
	if want == "" {
		return RestoreResult{}, ruleErr("Bản backup không có checksum SHA-256, không restore để tránh dùng file hỏng")
	}
	if !strings.EqualFold(want, sum) {
		return RestoreResult{}, ruleErr("Checksum không khớp (file trên S3 có thể bị hỏng): cần %s, nhận %s", want, sum)
	}
	if err := s.verifyFile(ctx, tmp); err != nil {
		return RestoreResult{}, err
	}
	return s.replaceWith(ctx, actor, tmp, sum, key, true)
}

// MaxUploadSize giới hạn file DB tải lên để restore.
const MaxUploadSize = 2 << 30 // 2 GiB

// RestoreUpload thay DB bằng file DB người dùng tải lên từ máy (VD bản đã tải về từ S3 trước đó):
// lưu tạm → kiểm SHA-256 nếu có (wantSum) → integrity_check, migration → backup DB hiện tại lên S3
// (nếu đã cấu hình S3; chưa cấu hình thì chỉ giữ file DB cũ tại chỗ) → thay file → migration → lịch sử.
// Phải gọi khi KHÔNG giữ DB.Hold().
func (s *Service) RestoreUpload(ctx context.Context, actor audit.Actor, src io.Reader, name, wantSum string) (RestoreResult, error) {
	if err := s.lock(); err != nil {
		return RestoreResult{}, err
	}
	defer s.busy.Unlock()

	tmp := filepath.Join(filepath.Dir(s.DB.Path), fmt.Sprintf(".restore-%d.db", s.now().UnixNano()))
	defer os.Remove(tmp)
	sum, err := download(io.NopCloser(io.LimitReader(src, MaxUploadSize+1)), tmp)
	if err != nil {
		return RestoreResult{}, ruleErr("Tải file lên lỗi: %v", err)
	}
	if fi, err := os.Stat(tmp); err == nil && fi.Size() > MaxUploadSize {
		return RestoreResult{}, ruleErr("File quá lớn (tối đa 2 GiB)")
	}
	if wantSum != "" && !strings.EqualFold(strings.TrimSpace(wantSum), sum) {
		return RestoreResult{}, ruleErr("Checksum không khớp: cần %s, nhận %s", wantSum, sum)
	}
	if err := s.verifyFile(ctx, tmp); err != nil {
		return RestoreResult{}, err
	}
	cfg, _, err := LoadConfig(ctx, s.DB.R)
	if err != nil {
		return RestoreResult{}, err
	}
	if name == "" {
		name = "upload.db"
	}
	return s.replaceWith(ctx, actor, tmp, sum, "tải lên: "+filepath.Base(name), cfg.ready())
}

// replaceWith thay DB bằng file tmp đã kiểm tra. preBackup: backup DB hiện tại lên S3 trước (lỗi thì hủy).
func (s *Service) replaceWith(ctx context.Context, actor audit.Actor, tmp, sum, source string, preBackup bool) (RestoreResult, error) {
	var pre Info
	if preBackup {
		var err error
		pre, err = s.backup(ctx, actor, KindPreRestore)
		if err != nil {
			return RestoreResult{}, fmt.Errorf("không backup được DB hiện tại trước khi restore, đã hủy restore: %w", err)
		}
	}
	keep := s.DB.Path + ".before-restore-" + s.now().UTC().Format("20060102T150405Z")
	if err := s.DB.Replace(tmp, keep); err != nil {
		return RestoreResult{}, err
	}
	s.cleanupKept()

	release := s.DB.Hold()
	defer release()
	migrated, err := s.DB.Migrate(ctx, s.Migrations)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("đã restore nhưng chạy migration lỗi: %w", err)
	}
	if migrated == nil {
		migrated = []string{}
	}
	res := RestoreResult{Key: source, PreRestoreKey: pre.Key, KeptFile: filepath.Base(keep), Migrated: migrated}
	hist := map[string]any{"file": source, "sha256": sum, "file DB cũ giữ tại": filepath.Base(keep)}
	if pre.Key != "" {
		hist["bản backup trước restore"] = pre.Key
	}
	if err := s.recordHistory(ctx, actor, "Restore từ backup", hist); err != nil {
		return res, err
	}
	if pre.Key != "" {
		_ = saveSetting(ctx, s.DB.W, keyLast, LastResult{At: s.now().UTC().Format(time.RFC3339), Kind: KindPreRestore, OK: true, Key: pre.Key})
	}
	s.log().Warn("đã restore DB", "source", source, "actor", actor.Name, "pre", pre.Key, "kept", keep)
	return res, nil
}

func download(rc io.ReadCloser, dst string) (string, error) {
	defer rc.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), rc); err != nil {
		f.Close()
		return "", ruleErr("Tải bản backup từ S3 lỗi: %v", err)
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Service) sidecarChecksum(ctx context.Context, st Store, key string) string {
	rc, _, err := st.Get(ctx, key+".sha256")
	if err != nil {
		return ""
	}
	defer rc.Close()
	b, _ := io.ReadAll(io.LimitReader(rc, 1024))
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// verifyFile: đúng là DB SQLite nguyên vẹn, có schema của app, không mới hơn app.
func (s *Service) verifyFile(ctx context.Context, p string) error {
	conn, err := sql.Open("sqlite", "file:"+filepath.ToSlash(p)+"?mode=ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	var check string
	if err := conn.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&check); err != nil {
		return ruleErr("File backup không phải DB SQLite hợp lệ: %v", err)
	}
	if check != "ok" {
		return ruleErr("File backup bị hỏng (integrity_check: %s)", check)
	}
	rows, err := conn.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return ruleErr("File backup không phải DB của ServerMNGT (thiếu schema_migrations)")
	}
	defer rows.Close()
	known := map[string]bool{}
	names, _ := fs.Glob(s.Migrations, "*.sql")
	for _, n := range names {
		known[strings.TrimSuffix(n, ".sql")] = true
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		if !known[v] {
			return ruleErr("Bản backup tạo bởi phiên bản app mới hơn (có migration %s), cần nâng cấp app trước khi restore", v)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var users int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return ruleErr("File backup không phải DB của ServerMNGT (thiếu bảng users)")
	}
	if users == 0 {
		return ruleErr("Bản backup không có tài khoản nào, restore sẽ không đăng nhập được")
	}
	return nil
}

// cleanupKept giữ KeepLocalBeforeRestore file DB cũ mới nhất.
func (s *Service) cleanupKept() {
	files, _ := filepath.Glob(s.DB.Path + ".before-restore-*")
	sort.Strings(files) // tên có thời gian UTC nên sắp theo chuỗi = theo thời gian
	for len(files) > KeepLocalBeforeRestore {
		_ = os.Remove(files[0])
		files = files[1:]
	}
}

// Status là trạng thái cho màn Backup.
type Status struct {
	Config  ConfigView  `json:"config"`
	Last    *LastResult `json:"last"`
	NextRun string      `json:"nextRun"` // RFC3339, "" khi tắt lịch
}

// GetStatus đọc cấu hình, kết quả lần gần nhất và lần chạy tới.
func (s *Service) GetStatus(ctx context.Context) (Status, error) {
	cfg, from, err := LoadConfig(ctx, s.DB.R)
	if err != nil {
		return Status{}, err
	}
	st := Status{Config: View(cfg, from)}
	var last LastResult
	if ok, err := loadSetting(ctx, s.DB.R, keyLast, &last); err != nil {
		return st, err
	} else if ok {
		st.Last = &last
	}
	if cfg.ScheduleEnabled && cfg.ready() {
		var day string
		_, _ = loadSetting(ctx, s.DB.R, keyLastDay, &day)
		st.NextRun = nextRun(s.now(), cfg.ScheduleTime, day).Format(time.RFC3339)
	}
	return st, nil
}

// nextRun: lần chạy tới theo giờ máy chủ. Hôm nay đã chạy (day = hôm nay) thì là ngày mai.
func nextRun(now time.Time, hhmm, lastDay string) time.Time {
	t, err := time.ParseInLocation("15:04", hhmm, now.Location())
	if err != nil {
		return time.Time{}
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if lastDay == now.Format("2006-01-02") {
		at = at.AddDate(0, 0, 1)
	} else if now.After(at) {
		at = now // quá giờ mà hôm nay chưa chạy: chạy bù ngay
	}
	return at
}

// RunScheduler chạy backup tự động mỗi ngày theo cấu hình, tới khi ctx bị hủy.
func (s *Service) RunScheduler(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		s.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) tick(ctx context.Context) {
	release := s.DB.Hold()
	defer release()
	cfg, _, err := LoadConfig(ctx, s.DB.R)
	if err != nil || !cfg.ScheduleEnabled || !cfg.ready() {
		return
	}
	now := s.now()
	var day string
	if _, err := loadSetting(ctx, s.DB.R, keyLastDay, &day); err != nil {
		return
	}
	if now.Before(nextRun(now, cfg.ScheduleTime, day)) {
		return
	}
	// Đánh dấu trước: mỗi ngày thử một lần, lỗi thì báo ở màn Backup (không thử lại liên tục).
	if err := saveSetting(ctx, s.DB.W, keyLastDay, now.Format("2006-01-02")); err != nil {
		s.log().Error("lưu ngày backup tự động", "err", err)
		return
	}
	if _, err := s.Backup(ctx, audit.Actor{Name: "tự động"}, KindAuto); err != nil {
		s.log().Error("backup tự động lỗi", "err", err)
		return
	}
	if n, err := s.applyRetention(ctx); err != nil {
		s.log().Error("xóa backup cũ lỗi", "err", err)
	} else if n > 0 {
		s.log().Info("đã xóa backup tự động cũ", "count", n)
	}
}

// IsRuleError cho biết err là lỗi hiển thị thẳng cho người dùng.
func IsRuleError(err error) (string, bool) {
	var re *RuleError
	if errors.As(err, &re) {
		return re.Msg, true
	}
	if errors.Is(err, ErrNotFound) {
		return "Không tìm thấy bản backup này trên S3", true
	}
	return "", false
}
