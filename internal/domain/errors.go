package domain

import (
	"errors"
	"fmt"
)

// ErrNotFound: đối tượng không tồn tại.
var ErrNotFound = errors.New("không tìm thấy")

// RuleError: thao tác vi phạm quy tắc nghiệp vụ hoặc dữ liệu nhập không hợp lệ.
// Error() là thông báo tiếng Việt hiển thị thẳng cho người dùng.
type RuleError struct{ Msg string }

func (e *RuleError) Error() string { return e.Msg }

func ruleErr(format string, a ...any) error {
	return &RuleError{Msg: fmt.Sprintf(format, a...)}
}
