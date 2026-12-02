package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/dbtest"
)

func TestRoleAtLeast(t *testing.T) {
	cases := []struct {
		r, min auth.Role
		want   bool
	}{
		{auth.RoleViewer, auth.RoleViewer, true},
		{auth.RoleViewer, auth.RoleOperator, false},
		{auth.RoleOperator, auth.RoleViewer, true},
		{auth.RoleOperator, auth.RoleAdmin, false},
		{auth.RoleAdmin, auth.RoleOperator, true},
		{auth.Role("lạ"), auth.RoleViewer, false},
		{auth.Role(""), auth.Role(""), false},
	}
	for _, c := range cases {
		if got := c.r.AtLeast(c.min); got != c.want {
			t.Errorf("%q.AtLeast(%q) = %v, muốn %v", c.r, c.min, got, c.want)
		}
	}
}

func TestParseRole(t *testing.T) {
	for in, want := range map[string]auth.Role{
		"Xem": auth.RoleViewer, "viewer": auth.RoleViewer,
		"Vận hành": auth.RoleOperator, "operator": auth.RoleOperator,
		"Quản trị": auth.RoleAdmin, " ADMIN ": auth.RoleAdmin,
	} {
		if got, ok := auth.ParseRole(in); !ok || got != want {
			t.Errorf("ParseRole(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := auth.ParseRole("root"); ok {
		t.Error("ParseRole(root) phải lỗi")
	}
}

func TestHashPassword(t *testing.T) {
	if _, err := auth.HashPassword("ngan"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("mật khẩu ngắn phải bị từ chối, err=%v", err)
	}
	h, err := auth.HashPassword("mat-khau-dai")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$2") {
		t.Fatalf("phải là bcrypt, được %q", h)
	}
	if !auth.CheckPassword(h, "mat-khau-dai") || auth.CheckPassword(h, "sai") {
		t.Fatal("CheckPassword sai")
	}
}

func TestCreateUserWritesHistory(t *testing.T) {
	d := dbtest.New(t)
	svc := auth.NewService(d)
	ctx := context.Background()

	u, err := svc.CreateUser(ctx, audit.Actor{Name: "cli"}, "admin", "mat-khau-dai", auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	var actor, action, newV string
	var objID int64
	err = d.R.QueryRow(`SELECT actor, action, object_id, new_value FROM history WHERE object_type = 'user'`).
		Scan(&actor, &action, &objID, &newV)
	if err != nil {
		t.Fatalf("thiếu dòng history: %v", err)
	}
	if actor != "cli" || objID != u.ID || !strings.Contains(newV, "Quản trị") {
		t.Fatalf("history sai: %s %s %d %s", actor, action, objID, newV)
	}
	if strings.Contains(newV, "mat-khau") {
		t.Fatal("history không được chứa mật khẩu")
	}

	if _, err := svc.CreateUser(ctx, audit.Actor{Name: "cli"}, "admin", "mat-khau-khac", auth.RoleViewer); !errors.Is(err, auth.ErrUserExists) {
		t.Fatalf("trùng username phải lỗi ErrUserExists, được %v", err)
	}
	if _, err := svc.CreateUser(ctx, audit.Actor{Name: "cli"}, "x", "mat-khau-dai", auth.Role("root")); !errors.Is(err, auth.ErrInvalidUser) {
		t.Fatalf("role lạ phải lỗi, được %v", err)
	}
}

func TestSetPassword(t *testing.T) {
	d := dbtest.New(t)
	svc := auth.NewService(d)
	ctx := context.Background()
	cli := audit.Actor{Name: "cli"}

	if _, err := svc.CreateUser(ctx, cli, "admin", "mat-khau-cu-1", auth.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := svc.Login(ctx, "admin", "mat-khau-cu-1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.SetPassword(ctx, cli, "admin", "ngan"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("mật khẩu ngắn phải lỗi, được %v", err)
	}
	if _, err := svc.SetPassword(ctx, cli, "khong-co", "mat-khau-moi-1"); !errors.Is(err, auth.ErrUserNotFound) {
		t.Fatalf("user không tồn tại phải lỗi, được %v", err)
	}
	u, err := svc.SetPassword(ctx, cli, " admin ", "mat-khau-moi-1")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != auth.RoleAdmin {
		t.Fatalf("role không được đổi: %+v", u)
	}

	if _, _, _, err := svc.Login(ctx, "admin", "mat-khau-cu-1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("mật khẩu cũ phải hết hiệu lực, được %v", err)
	}
	if _, _, _, err := svc.Login(ctx, "admin", "mat-khau-moi-1"); err != nil {
		t.Fatalf("mật khẩu mới phải đăng nhập được: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("phiên cũ phải bị hủy, được %v", err)
	}

	var n int
	var newV string
	if err := d.R.QueryRow(`SELECT COUNT(*), MAX(new_value) FROM history WHERE action = 'Đặt lại mật khẩu'`).Scan(&n, &newV); err != nil || n != 1 {
		t.Fatalf("phải có đúng 1 dòng history, được %d (%v)", n, err)
	}
	if strings.Contains(newV, "mat-khau") || strings.Contains(newV, "$2") {
		t.Fatal("history không được chứa mật khẩu hay hash")
	}
}

func TestLoginSessionLifecycle(t *testing.T) {
	d := dbtest.New(t)
	svc := auth.NewService(d)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }

	if _, err := svc.CreateUser(ctx, audit.Actor{Name: "cli"}, "an", "mat-khau-dai", auth.RoleViewer); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := svc.Login(ctx, "an", "sai-mat-khau"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("sai mật khẩu: %v", err)
	}
	if _, _, _, err := svc.Login(ctx, "khong-co", "mat-khau-dai"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("user không tồn tại: %v", err)
	}

	u, token, exp, err := svc.Login(ctx, "an", "mat-khau-dai")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != auth.RoleViewer || !exp.Equal(now.Add(auth.SessionTTL)) {
		t.Fatalf("login trả về sai: %+v %v", u, exp)
	}

	var stored string
	if err := d.R.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil || stored == token {
		t.Fatal("DB phải lưu hash của token, không lưu token gốc")
	}

	if got, err := svc.Authenticate(ctx, token); err != nil || got.Username != "an" {
		t.Fatalf("Authenticate: %+v %v", got, err)
	}
	if _, err := svc.Authenticate(ctx, token+"x"); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("token lạ phải lỗi: %v", err)
	}

	now = now.Add(auth.SessionTTL + time.Second)
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("phiên hết hạn phải lỗi: %v", err)
	}

	now = now.Add(-auth.SessionTTL)
	if err := svc.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("sau logout phải lỗi: %v", err)
	}
}
