package auth

import "strings"

// Role là quyền của người dùng; giá trị khớp CHECK trong bảng users.
type Role string

const (
	RoleViewer   Role = "Xem"
	RoleOperator Role = "Vận hành"
	RoleAdmin    Role = "Quản trị"
)

func (r Role) level() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleOperator:
		return 2
	case RoleAdmin:
		return 3
	}
	return 0
}

// Valid cho biết r có phải một trong 3 role hợp lệ.
func (r Role) Valid() bool { return r.level() > 0 }

// AtLeast cho biết r có quyền bằng hoặc cao hơn min. Role không hợp lệ luôn false.
func (r Role) AtLeast(min Role) bool { return r.Valid() && r.level() >= min.level() }

// ParseRole nhận tên tiếng Việt hoặc bí danh tiếng Anh (viewer, operator, admin).
func ParseRole(s string) (Role, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "xem", "viewer":
		return RoleViewer, true
	case "vận hành", "van hanh", "operator":
		return RoleOperator, true
	case "quản trị", "quan tri", "admin":
		return RoleAdmin, true
	}
	return "", false
}
