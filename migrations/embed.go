// Package migrations nhúng các file migration SQL vào binary.
// Quy ước: thay đổi schema = thêm file mới (số thứ tự tăng dần), không sửa file cũ.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
