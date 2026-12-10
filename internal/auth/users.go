package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/vphnguyen/servermngt/internal/audit"
)

var (
	// ErrSelfChange: không tự khóa hoặc tự đổi role của chính mình (tránh tự khóa mình ra ngoài).
	ErrSelfChange = errors.New("không tự đổi role hoặc tự khóa tài khoản của chính mình")
	// ErrLastAdmin: phải luôn còn ít nhất một tài khoản Quản trị đang hoạt động.
	ErrLastAdmin = errors.New("phải còn ít nhất một tài khoản Quản trị đang hoạt động")
	// ErrSelfDelete: không tự xóa tài khoản của chính mình.
	ErrSelfDelete = errors.New("không tự xóa tài khoản của chính mình")
)

// UserInfo là một dòng trong màn quản trị người dùng.
type UserInfo struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	Role        Role    `json:"role"`
	Disabled    bool    `json:"disabled"`
	CreatedAt   *string `json:"createdAt"`   // UTC 'YYYY-MM-DD HH:MM:SS'; nil với tài khoản tạo trước khi có cột này
	LastLoginAt *string `json:"lastLoginAt"` // nil = chưa đăng nhập lần nào (từ khi có cột này)
	Sessions    int     `json:"sessions"`    // số phiên còn hạn
}

// ListUsers trả về mọi người dùng, xếp theo tên.
func (s *Service) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := s.db.R.QueryContext(ctx, `
SELECT u.id, u.username, u.role, u.disabled, u.created_at, u.last_login_at,
       (SELECT count(*) FROM sessions se WHERE se.user_id = u.id AND se.expires_at > ?)
  FROM users u ORDER BY lower(u.username)`, ts(s.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserInfo{}
	for rows.Next() {
		var u UserInfo
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.Disabled, &u.CreatedAt, &u.LastLoginAt, &u.Sessions); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserUpdate: chỉ trường khác nil mới đổi.
type UserUpdate struct {
	Role     *Role `json:"role"`
	Disabled *bool `json:"disabled"`
}

// UpdateUser đổi role và/hoặc khóa/mở khóa người dùng id. Khóa tài khoản thì hủy mọi phiên.
// Ghi history trong cùng transaction.
func (s *Service) UpdateUser(ctx context.Context, actor audit.Actor, id int64, upd UserUpdate) (UserInfo, error) {
	if upd.Role != nil && !upd.Role.Valid() {
		return UserInfo{}, ErrInvalidUser
	}
	if actor.UserID != nil && *actor.UserID == id {
		return UserInfo{}, ErrSelfChange
	}
	tx, err := s.db.W.BeginTx(ctx, nil)
	if err != nil {
		return UserInfo{}, err
	}
	defer tx.Rollback()

	var cur UserInfo
	err = tx.QueryRowContext(ctx, `SELECT id, username, role, disabled FROM users WHERE id = ?`, id).
		Scan(&cur.ID, &cur.Username, &cur.Role, &cur.Disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return UserInfo{}, ErrUserNotFound
	}
	if err != nil {
		return UserInfo{}, err
	}

	next := cur
	if upd.Role != nil {
		next.Role = *upd.Role
	}
	if upd.Disabled != nil {
		next.Disabled = *upd.Disabled
	}
	if next.Role == cur.Role && next.Disabled == cur.Disabled {
		return cur, tx.Commit()
	}

	// Người này đang là Quản trị hoạt động và sắp mất quyền đó → phải còn người khác.
	if cur.Role == RoleAdmin && !cur.Disabled && (next.Role != RoleAdmin || next.Disabled) {
		var others int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM users WHERE role = ? AND disabled = 0 AND id <> ?`, string(RoleAdmin), id).Scan(&others); err != nil {
			return UserInfo{}, err
		}
		if others == 0 {
			return UserInfo{}, ErrLastAdmin
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE users SET role = ?, disabled = ? WHERE id = ?`,
		string(next.Role), next.Disabled, id); err != nil {
		return UserInfo{}, err
	}
	if next.Disabled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return UserInfo{}, err
		}
	}

	oldV, newV := map[string]any{}, map[string]any{}
	action := "Sửa người dùng"
	if next.Role != cur.Role {
		oldV["role"], newV["role"] = cur.Role, next.Role
		action = "Đổi role"
	}
	if next.Disabled != cur.Disabled {
		oldV["trạng thái"], newV["trạng thái"] = statusText(cur.Disabled), statusText(next.Disabled)
		action = map[bool]string{true: "Khóa tài khoản", false: "Mở khóa tài khoản"}[next.Disabled]
		if next.Role != cur.Role {
			action = "Sửa người dùng"
		}
	}
	oldV["username"] = cur.Username
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "user", ObjectID: &id, Action: action, Old: oldV, New: newV,
	}); err != nil {
		return UserInfo{}, err
	}
	if err := tx.Commit(); err != nil {
		return UserInfo{}, err
	}
	return next, nil
}

// DeleteUser xóa hẳn tài khoản id nhưng giữ lịch sử: các dòng history của người này vẫn còn
// (cột actor giữ tên đăng nhập), chỉ bỏ liên kết user_id. Phiên đăng nhập bị xóa theo (ON DELETE CASCADE).
// Không tự xóa mình; không xóa Quản trị đang hoạt động cuối cùng. Ghi history trong cùng transaction.
func (s *Service) DeleteUser(ctx context.Context, actor audit.Actor, id int64) error {
	if actor.UserID != nil && *actor.UserID == id {
		return ErrSelfDelete
	}
	tx, err := s.db.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var cur UserInfo
	err = tx.QueryRowContext(ctx, `SELECT id, username, role, disabled FROM users WHERE id = ?`, id).
		Scan(&cur.ID, &cur.Username, &cur.Role, &cur.Disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if cur.Role == RoleAdmin && !cur.Disabled {
		var others int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM users WHERE role = ? AND disabled = 0 AND id <> ?`, string(RoleAdmin), id).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE history SET user_id = NULL WHERE user_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "user", ObjectID: &id, Action: "Xóa người dùng",
		Old: map[string]any{"username": cur.Username, "role": cur.Role, "trạng thái": statusText(cur.Disabled)},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func statusText(disabled bool) string {
	if disabled {
		return "Đã khóa"
	}
	return "Hoạt động"
}

// SetPasswordByID đặt lại mật khẩu cho người dùng id (xem SetPassword).
func (s *Service) SetPasswordByID(ctx context.Context, actor audit.Actor, id int64, password string) (User, error) {
	var username string
	err := s.db.R.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, id).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("tìm người dùng: %w", err)
	}
	return s.SetPassword(ctx, actor, username, password)
}
