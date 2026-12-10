package version

import "testing"

func TestGet(t *testing.T) {
	if Get() == "" {
		t.Fatal("file VERSION rỗng")
	}
	old := Version
	defer func() { Version = old }()
	Version = " 2.0.1 "
	if got := Get(); got != "2.0.1" {
		t.Fatalf("version đặt lúc build phải được dùng: %q", got)
	}
}
