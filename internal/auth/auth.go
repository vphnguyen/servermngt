// Package auth: đăng nhập, phiên (session cookie), mật khẩu bcrypt, 3 role.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// SessionTTL là thời gian sống mặc định của một phiên.
const SessionTTL = 12 * time.Hour

const minPasswordLen = 8

var (
	ErrInvalidCredentials = errors.New("sai tên đăng nhập hoặc mật khẩu")
	ErrNoSession          = errors.New("chưa đăng nhập hoặc phiên đã hết hạn")
	ErrUserExists         = errors.New("tên đăng nhập đã tồn tại")
	ErrWeakPassword       = errors.New("mật khẩu phải có ít nhất 8 ký tự")
	ErrInvalidUser        = errors.New("tên đăng nhập hoặc role không hợp lệ")
	ErrUserNotFound       = errors.New("không có người dùng này")
)

// User là người dùng đã xác thực.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     Role   `json:"role"`
}

// Service xử lý đăng nhập và phiên.
type Service struct {
	db  *db.DB
	TTL time.Duration
	Now func() time.Time
}

func NewService(d *db.DB) *Service {
	return &Service{db: d, TTL: SessionTTL, Now: time.Now}
}

// Định dạng giống datetime('now') của SQLite để so sánh chuỗi được.
const timeLayout = "2006-01-02 15:04:05"

func ts(t time.Time) string { return t.UTC().Format(timeLayout) }

// HashPassword băm bằng bcrypt. KHÔNG dùng MD5.
func HashPassword(pw string) (string, error) {
	if utf8.RuneCountInString(pw) < minPasswordLen {
		return "", ErrWeakPassword
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword so mật khẩu với hash bcrypt.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// dummyHash dùng khi username không tồn tại, để thời gian phản hồi như nhau.
var dummyHash = sync.OnceValue(func() []byte {
	b, _ := bcrypt.GenerateFromPassword([]byte("không-phải-mật-khẩu-thật"), bcrypt.DefaultCost)
	return b
})

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Login kiểm tra mật khẩu và tạo phiên mới. Trả về token gốc (để đặt cookie).
func (s *Service) Login(ctx context.Context, username, password string) (User, string, time.Time, error) {
	var u User
	var hash string
	var disabled bool
	err := s.db.R.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, disabled FROM users WHERE username = ?`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &hash, &u.Role, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return User{}, "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, "", time.Time{}, err
	}
	// Tài khoản bị khóa báo giống sai mật khẩu: không tiết lộ tài khoản có tồn tại.
	if !CheckPassword(hash, password) || disabled {
		return User{}, "", time.Time{}, ErrInvalidCredentials
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return User{}, "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.Now()
	exp := now.Add(s.TTL)

	if _, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, ts(now)); err != nil {
		return User{}, "", time.Time{}, err
	}
	if _, err := s.db.W.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), u.ID, ts(now), ts(exp)); err != nil {
		return User{}, "", time.Time{}, err
	}
	if _, err := s.db.W.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, ts(now), u.ID); err != nil {
		return User{}, "", time.Time{}, err
	}
	return u, token, exp, nil
}

// Authenticate trả về người dùng của phiên còn hạn.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrNoSession
	}
	var u User
	err := s.db.R.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.role
		   FROM sessions s JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = ? AND s.expires_at > ? AND u.disabled = 0`,
		hashToken(token), ts(s.Now())).Scan(&u.ID, &u.Username, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	return u, err
}

// Logout xóa phiên.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

// CreateUser tạo người dùng và ghi history trong cùng transaction.
func (s *Service) CreateUser(ctx context.Context, actor audit.Actor, username, password string, role Role) (User, error) {
	username = strings.TrimSpace(username)
	if username == "" || !role.Valid() {
		return User{}, ErrInvalidUser
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}

	tx, err := s.db.W.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO users(username, password_hash, role, created_at) VALUES (?, ?, ?, ?)`,
		username, hash, string(role), ts(s.Now()))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrUserExists
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor:      actor,
		ObjectType: "user",
		ObjectID:   &id,
		Action:     "Tạo người dùng",
		New:        map[string]string{"username": username, "role": string(role)},
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: id, Username: username, Role: role}, nil
}

// SetPassword đặt lại mật khẩu, hủy mọi phiên đang mở của người dùng đó
// và ghi history (không ghi mật khẩu/hash) trong cùng transaction.
func (s *Service) SetPassword(ctx context.Context, actor audit.Actor, username, password string) (User, error) {
	username = strings.TrimSpace(username)
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}

	tx, err := s.db.W.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var u User
	err = tx.QueryRowContext(ctx, `SELECT id, username, role FROM users WHERE username = ?`, username).
		Scan(&u.ID, &u.Username, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, u.ID); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, u.ID); err != nil {
		return User{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor:      actor,
		ObjectType: "user",
		ObjectID:   &u.ID,
		Action:     "Đặt lại mật khẩu",
		New:        map[string]string{"username": u.Username},
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return u, nil
}
