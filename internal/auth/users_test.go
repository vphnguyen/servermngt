package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestUserAdminRules(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	svc := auth.NewService(d)
	sys := audit.Actor{Name: "test"}
	admin, err := svc.CreateUser(ctx, sys, "qt", "mat-khau-dai", auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	op, err := svc.CreateUser(ctx, sys, "vh", "mat-khau-dai", auth.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	asAdmin := audit.Actor{UserID: &admin.ID, Name: admin.Username}

	// Không tự khóa / tự hạ quyền.
	yes := true
	if _, err := svc.UpdateUser(ctx, asAdmin, admin.ID, auth.UserUpdate{Disabled: &yes}); !errors.Is(err, auth.ErrSelfChange) {
		t.Errorf("tự khóa: err = %v", err)
	}
	// Không để mất Quản trị cuối cùng (người khác thao tác, ví dụ từ CLI).
	viewer := auth.RoleViewer
	if _, err := svc.UpdateUser(ctx, sys, admin.ID, auth.UserUpdate{Role: &viewer}); !errors.Is(err, auth.ErrLastAdmin) {
		t.Errorf("hạ Quản trị cuối: err = %v", err)
	}

	// Khóa tài khoản: phiên đang mở mất hiệu lực, không đăng nhập lại được.
	_, token, _, err := svc.Login(ctx, "vh", "mat-khau-dai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateUser(ctx, asAdmin, op.ID, auth.UserUpdate{Disabled: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("phiên của tài khoản bị khóa vẫn dùng được: %v", err)
	}
	if _, _, _, err := svc.Login(ctx, "vh", "mat-khau-dai"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("tài khoản bị khóa vẫn đăng nhập được: %v", err)
	}

	// Mở khóa + đổi role + đặt lại mật khẩu theo id.
	no := false
	if _, err := svc.UpdateUser(ctx, asAdmin, op.ID, auth.UserUpdate{Disabled: &no, Role: &viewer}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPasswordByID(ctx, asAdmin, op.ID, "mat-khau-moi-1"); err != nil {
		t.Fatal(err)
	}
	u, _, _, err := svc.Login(ctx, "vh", "mat-khau-moi-1")
	if err != nil || u.Role != auth.RoleViewer {
		t.Fatalf("đăng nhập sau khi mở khóa: %v %+v", err, u)
	}

	list, err := svc.ListUsers(ctx)
	if err != nil || len(list) != 2 || list[1].LastLoginAt == nil || list[1].Sessions != 1 {
		t.Fatalf("danh sách: %v %+v", err, list)
	}
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'user'`).Scan(&n); err != nil || n != 5 {
		t.Errorf("lịch sử user = %d (%v), muốn 5: tạo×2, khóa, mở khóa+role, đặt mật khẩu", n, err)
	}
}

func TestDeleteUserKeepsHistory(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	svc := auth.NewService(d)
	sys := audit.Actor{Name: "test"}
	admin, err := svc.CreateUser(ctx, sys, "qt", "mat-khau-dai", auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	op, err := svc.CreateUser(ctx, sys, "vh", "mat-khau-dai", auth.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	asAdmin := audit.Actor{UserID: &admin.ID, Name: admin.Username}
	asOp := audit.Actor{UserID: &op.ID, Name: op.Username}

	// vh thao tác → có dòng history gắn user_id của vh; vh đang có phiên.
	if _, err := svc.SetPasswordByID(ctx, asOp, op.ID, "mat-khau-moi-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.Login(ctx, "vh", "mat-khau-moi-1"); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := d.R.QueryRow(`SELECT count(*) FROM history WHERE actor = 'vh'`).Scan(&before); err != nil || before == 0 {
		t.Fatalf("chưa có lịch sử của vh: %d %v", before, err)
	}

	if err := svc.DeleteUser(ctx, asAdmin, admin.ID); !errors.Is(err, auth.ErrSelfDelete) {
		t.Errorf("tự xóa: %v", err)
	}
	if err := svc.DeleteUser(ctx, sys, admin.ID); !errors.Is(err, auth.ErrLastAdmin) {
		t.Errorf("xóa Quản trị cuối: %v", err)
	}
	if err := svc.DeleteUser(ctx, asAdmin, 9999); !errors.Is(err, auth.ErrUserNotFound) {
		t.Errorf("xóa người không có: %v", err)
	}
	if err := svc.DeleteUser(ctx, asAdmin, op.ID); err != nil {
		t.Fatal(err)
	}

	var users, sessions, after, linked int
	_ = d.R.QueryRow(`SELECT count(*) FROM users WHERE id = ?`, op.ID).Scan(&users)
	_ = d.R.QueryRow(`SELECT count(*) FROM sessions WHERE user_id = ?`, op.ID).Scan(&sessions)
	_ = d.R.QueryRow(`SELECT count(*) FROM history WHERE actor = 'vh'`).Scan(&after)
	_ = d.R.QueryRow(`SELECT count(*) FROM history WHERE user_id = ?`, op.ID).Scan(&linked)
	if users != 0 || sessions != 0 {
		t.Errorf("còn user %d / phiên %d", users, sessions)
	}
	if after != before || linked != 0 {
		t.Errorf("lịch sử của vh: trước %d, sau %d, còn gắn user_id %d", before, after, linked)
	}
	var action string
	if err := d.R.QueryRow(`SELECT action FROM history WHERE object_type = 'user' AND object_id = ? ORDER BY id DESC LIMIT 1`, op.ID).Scan(&action); err != nil || action != "Xóa người dùng" {
		t.Errorf("không ghi lịch sử xóa: %q %v", action, err)
	}
	// Nhãn đối tượng của tài khoản đã xóa vẫn hiện tên (lấy từ giá trị đã ghi).
	page, err := domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"user"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range page.Items {
		if h.ObjectID != nil && *h.ObjectID == op.ID && h.ObjectLabel != "vh" {
			t.Errorf("nhãn lịch sử user đã xóa: %q (%s)", h.ObjectLabel, h.Action)
		}
	}
	if _, _, _, err := svc.Login(ctx, "vh", "mat-khau-moi-1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("tài khoản đã xóa vẫn đăng nhập được: %v", err)
	}
}
