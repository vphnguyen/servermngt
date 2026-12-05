package backup

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/migrations"
)

// memStore là S3 giả trong bộ nhớ.
type memStore struct {
	mu   sync.Mutex
	objs map[string]memObj
	now  func() time.Time
}

type memObj struct {
	data []byte
	meta map[string]string
	at   time.Time
}

func (m *memStore) Check(context.Context) error { return nil }

func (m *memStore) Put(_ context.Context, key string, r io.Reader, _ int64, meta map[string]string) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objs[key] = memObj{data: b, meta: lowerMeta(meta), at: m.now()}
	return nil
}

func (m *memStore) Stat(_ context.Context, key string) (Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[key]
	if !ok {
		return Object{}, ErrNotFound
	}
	return Object{Key: key, Size: int64(len(o.data)), LastModified: o.at, Meta: o.meta}, nil
}

func (m *memStore) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	obj, err := m.Stat(ctx, key)
	if err != nil {
		return nil, Object{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return io.NopCloser(bytes.NewReader(m.objs[key].data)), obj, nil
}

func (m *memStore) List(_ context.Context, prefix string) ([]Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Object
	for k, o := range m.objs {
		if strings.HasPrefix(k, prefix) {
			out = append(out, Object{Key: k, Size: int64(len(o.data)), LastModified: o.at})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Key < out[b].Key })
	return out, nil
}

func (m *memStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objs, key)
	return nil
}

type fixture struct {
	svc   *Service
	store *memStore
	actor audit.Actor
}

func setup(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	u, err := auth.NewService(d).CreateUser(ctx, audit.Actor{Name: "test"}, "qt", "mat-khau-dai", auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	now := func() time.Time { // mỗi lần gọi tăng 1 giây để tên file không trùng
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(time.Second)
		return clock
	}
	st := &memStore{objs: map[string]memObj{}, now: now}
	svc := &Service{DB: d, Migrations: migrations.FS, Now: now, NewStore: func(Config) (Store, error) { return st, nil }}
	actor := audit.Actor{UserID: &u.ID, Name: u.Username}
	if _, err := SaveConfig(ctx, d, actor, ConfigUpdate{Config: Config{
		Endpoint: "http://minio.local:9000", Bucket: "backup", Prefix: "/sm/", AccessKey: "ak", SecretKey: "sk",
		ScheduleTime: "02:00", Retention: 2,
	}}); err != nil {
		t.Fatal(err)
	}
	return fixture{svc: svc, store: st, actor: actor}
}

func TestConfigHidesSecretAndKeepsIt(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	st, err := f.svc.GetStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Config
	if c.SecretKey != "" || !c.HasSecret || !c.Ready || c.Endpoint != "minio.local:9000" || c.UseSSL || c.Prefix != "sm/" {
		t.Fatalf("cấu hình: %+v", c)
	}
	// Lưu lại không gửi secret → giữ secret cũ.
	v, err := SaveConfig(ctx, f.svc.DB, f.actor, ConfigUpdate{Config: Config{
		Endpoint: "minio.local:9000", Bucket: "backup", AccessKey: "ak2", ScheduleTime: "03:30", Retention: 5,
	}})
	if err != nil || !v.HasSecret || v.AccessKey != "ak2" {
		t.Fatalf("%v %+v", err, v)
	}
	var hist string
	_ = f.svc.DB.R.QueryRow(`SELECT group_concat(coalesce(old_value, '') || new_value) FROM history WHERE object_type = 'backup'`).Scan(&hist)
	if strings.Contains(hist, `"sk"`) {
		t.Error("lịch sử chứa secret key")
	}
	if _, err := SaveConfig(ctx, f.svc.DB, f.actor, ConfigUpdate{Config: Config{ScheduleTime: "25:00"}}); err == nil {
		t.Error("giờ sai phải báo lỗi")
	}
	t.Setenv("SERVERMNGT_S3_BUCKET", "tu-env")
	st, _ = f.svc.GetStatus(ctx)
	if st.Config.Bucket != "tu-env" || len(st.Config.FromEnv) != 1 {
		t.Errorf("biến môi trường phải ghi đè: %+v", st.Config)
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	d := f.svc.DB

	info, err := f.svc.Backup(ctx, f.actor, KindManual)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(info.Key, "sm/servermngt-") || len(info.SHA256) != 64 || info.Schema == "" {
		t.Fatalf("info: %+v", info)
	}
	if _, ok := f.store.objs[info.Key+".sha256"]; !ok {
		t.Error("thiếu file .sha256")
	}

	// Đổi dữ liệu sau khi backup.
	if _, err := d.W.Exec(`INSERT INTO sites(name) VALUES ('SAU-BACKUP')`); err != nil {
		t.Fatal(err)
	}

	// Đang có request giữ DB: restore phải chờ.
	release := d.Hold()
	done := make(chan error, 1)
	var res RestoreResult
	go func() {
		var err error
		res, err = f.svc.Restore(ctx, f.actor, info.Key)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("restore không chờ request đang chạy: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM sites WHERE name = 'SAU-BACKUP'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("restore chưa đưa dữ liệu về bản backup: n=%d err=%v", n, err)
	}
	if res.PreRestoreKey == "" || !strings.Contains(res.PreRestoreKey, KindPreRestore) {
		t.Errorf("thiếu bản backup trước restore: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(d.Path), res.KeptFile)); err != nil {
		t.Errorf("không giữ file DB cũ: %v", err)
	}
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE action = 'Restore từ backup'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("thiếu lịch sử restore trong DB mới: %d %v", n, err)
	}
	// Bản trước restore chứa dữ liệu "SAU-BACKUP": restore lại bản đó thì dữ liệu quay về.
	if _, err := f.svc.Restore(ctx, f.actor, res.PreRestoreKey); err != nil {
		t.Fatal(err)
	}
	if err := d.R.QueryRow(`SELECT count(*) FROM sites WHERE name = 'SAU-BACKUP'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("restore bản trước restore sai: %d %v", n, err)
	}

	list, err := f.svc.List(ctx)
	if err != nil || len(list) != 3 || list[0].At < list[len(list)-1].At {
		t.Fatalf("danh sách: %v %+v", err, list)
	}
}

func TestRestoreRejectsBadFiles(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	info, err := f.svc.Backup(ctx, f.actor, KindManual)
	if err != nil {
		t.Fatal(err)
	}
	// File bị sửa → checksum lệch.
	o := f.store.objs[info.Key]
	bad := append([]byte{}, o.data...)
	bad[len(bad)-1] ^= 0xff
	f.store.objs[info.Key] = memObj{data: bad, meta: o.meta, at: o.at}
	if _, err := f.svc.Restore(ctx, f.actor, info.Key); err == nil || !strings.Contains(err.Error(), "Checksum") {
		t.Errorf("phải chặn checksum lệch, err = %v", err)
	}
	// Tên ngoài prefix / không phải .db.
	for _, k := range []string{"khac/x.db", "sm/x.db.sha256", "sm/../x.db"} {
		if _, err := f.svc.Restore(ctx, f.actor, k); err == nil {
			t.Errorf("phải chặn key %q", k)
		}
	}
	// File không phải SQLite (checksum đúng).
	junk := []byte("không phải sqlite")
	sum := sha256Hex(junk)
	f.store.objs["sm/rac.db"] = memObj{data: junk, meta: map[string]string{"sha256": sum}, at: time.Now()}
	if _, err := f.svc.Restore(ctx, f.actor, "sm/rac.db"); err == nil {
		t.Error("phải chặn file không phải SQLite")
	}
	// DB hiện tại không bị đụng tới.
	var n int
	if err := f.svc.DB.R.QueryRow(`SELECT count(*) FROM servers`).Scan(&n); err != nil || n != 3 {
		t.Errorf("DB hiện tại bị ảnh hưởng: %d %v", n, err)
	}
}

func sha256Hex(b []byte) string {
	p := os.TempDir() + "/sm-sha-test"
	_ = os.WriteFile(p, b, 0o600)
	defer os.Remove(p)
	s, _, _ := fileSHA256(p)
	return s
}

func TestSchedulerAndRetention(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// Bật lịch 00:30, giữ 2 bản tự động.
	if _, err := SaveConfig(ctx, f.svc.DB, f.actor, ConfigUpdate{Config: Config{
		Endpoint: "minio.local:9000", Bucket: "backup", Prefix: "sm/", AccessKey: "ak",
		ScheduleEnabled: true, ScheduleTime: "00:30", Retention: 2,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Backup(ctx, f.actor, KindManual); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 3, 1, 0, 0, 0, time.Local)
	for i := 0; i < 3; i++ {
		at := day.AddDate(0, 0, i)
		f.svc.Now = func() time.Time { at = at.Add(time.Second); return at }
		f.store.now = f.svc.Now
		f.svc.tick(ctx) // quá giờ, hôm nay chưa chạy → chạy
		f.svc.tick(ctx) // cùng ngày → không chạy lại
	}
	list, err := f.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var auto, manual int
	for _, b := range list {
		switch b.Kind {
		case KindAuto:
			if b.Actor != "tự động" {
				t.Errorf("tên người tạo có dấu bị hỏng: %q", b.Actor)
			}
			auto++
		case KindManual:
			manual++
		}
	}
	if auto != 2 || manual != 1 {
		t.Errorf("giữ lại %d bản tự động (muốn 2), %d bản thủ công (muốn 1): %+v", auto, manual, list)
	}
	st, _ := f.svc.GetStatus(ctx)
	if st.Last == nil || !st.Last.OK || st.Last.Kind != KindAuto || st.NextRun == "" {
		t.Errorf("trạng thái: %+v", st)
	}
}

// Restore từ file tải lên: file đã tải về từ S3 → upload lại → dữ liệu về bản đó; checksum sai / file rác bị chặn.
func TestRestoreUpload(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	d := f.svc.DB
	info, err := f.svc.Backup(ctx, f.actor, KindManual)
	if err != nil {
		t.Fatal(err)
	}
	file := append([]byte{}, f.store.objs[info.Key].data...)
	if _, err := d.W.Exec(`INSERT INTO sites(name) VALUES ('SAU-BACKUP')`); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.RestoreUpload(ctx, f.actor, bytes.NewReader(file), "x.db", strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "Checksum") {
		t.Fatalf("checksum sai phải bị chặn: %v", err)
	}
	if _, err := f.svc.RestoreUpload(ctx, f.actor, strings.NewReader("rác"), "rac.db", ""); err == nil {
		t.Fatal("file không phải SQLite phải bị chặn")
	}
	res, err := f.svc.RestoreUpload(ctx, f.actor, bytes.NewReader(file), "servermngt-x.db", info.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM sites WHERE name = 'SAU-BACKUP'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("restore upload chưa đưa dữ liệu về bản backup: n=%d err=%v", n, err)
	}
	if res.PreRestoreKey == "" || !strings.Contains(res.Key, "servermngt-x.db") {
		t.Fatalf("kết quả: %+v", res)
	}
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE action = 'Restore từ backup'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("thiếu lịch sử restore: %d %v", n, err)
	}
}
