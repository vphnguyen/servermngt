package domain

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Một subnet có thể có nhiều gateway, lưu ở ip_ranges.gateway dạng "10.0.0.1, 10.0.0.2" (FormatGateways).
// Gateway được giữ chỗ như network / broadcast (quy tắc 2). Anycast không giữ chỗ nên không có gateway.

// AddGateway đặt thêm một gateway cho subnet (Vận hành).
// Chặn: Anycast / Master Subnet, địa chỉ ngoài subnet, network / broadcast, đã là gateway, đang được cấp IP.
func AddGateway(ctx context.Context, d *db.DB, actor audit.Actor, rangeID int64, address string) (string, error) {
	var out string
	err := inTx(ctx, d, func(tx *sql.Tx) error {
		cidr, link, cur, err := loadRangeGateways(ctx, tx, rangeID)
		if err != nil {
			return err
		}
		if link == "Anycast" {
			return ruleErr("Subnet Anycast không giữ chỗ gateway, network, broadcast: không đặt gateway")
		}
		if link == "Parent" {
			return ruleErr("Master Subnet không có gateway: đặt gateway ở subnet con")
		}
		r, err := ParseRange(cidr, cur)
		if err != nil {
			return ruleErr("Subnet %s lỗi dữ liệu: %v", cidr, err)
		}
		a, ok := ParseIPv4(address)
		switch {
		case !ok:
			return ruleErr("Địa chỉ IP không hợp lệ: %q", strings.TrimSpace(address))
		case !r.Contains(a):
			return ruleErr("%s không thuộc subnet %s", a, cidr)
		case a == r.Network() || a == r.Broadcast():
			return ruleErr("%s là địa chỉ network/broadcast, không làm gateway được", a)
		case r.IsGateway(a):
			return ruleErr("%s đã là gateway của %s", a, cidr)
		}
		if holder := addrHolder(ctx, tx, a.String()); holder != "" {
			return ruleErr("%s đang được cấp %s: xóa IP đó trước khi đặt làm gateway", a, holder)
		}
		gws := append(slices.Clone(r.Gateways), a)
		slices.SortFunc(gws, func(x, y netip.Addr) int { return x.Compare(y) })
		out = FormatGateways(gws)
		return saveGateways(ctx, tx, actor, rangeID, "Thêm gateway", cur, out)
	})
	return out, err
}

// RemoveGateway bỏ một gateway khỏi subnet (Vận hành); địa chỉ thành trống.
func RemoveGateway(ctx context.Context, d *db.DB, actor audit.Actor, rangeID int64, address string) (string, error) {
	var out string
	err := inTx(ctx, d, func(tx *sql.Tx) error {
		cidr, _, cur, err := loadRangeGateways(ctx, tx, rangeID)
		if err != nil {
			return err
		}
		gws, err := ParseGateways(cur)
		if err != nil {
			return ruleErr("Subnet %s lỗi dữ liệu: %v", cidr, err)
		}
		a, ok := ParseIPv4(address)
		if !ok || !slices.Contains(gws, a) {
			return ruleErr("%s không phải gateway của %s", strings.TrimSpace(address), cidr)
		}
		out = FormatGateways(slices.DeleteFunc(gws, func(g netip.Addr) bool { return g == a }))
		return saveGateways(ctx, tx, actor, rangeID, "Bỏ gateway", cur, out)
	})
	return out, err
}

func loadRangeGateways(ctx context.Context, tx *sql.Tx, id int64) (cidr, link, gateway string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT cidr, link, coalesce(gateway, '') FROM ip_ranges WHERE id = ?`, id).Scan(&cidr, &link, &gateway)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func saveGateways(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, action, old, next string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ip_ranges SET gateway = ? WHERE id = ?`, nullStr(next), id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "range", ObjectID: &id, Action: action,
		Old: map[string]any{"gateway": old}, New: map[string]any{"gateway": next},
	})
}

// ---------- Cài đặt: số IP đầu làm gateway khi tạo subnet mới ----------

const (
	keyGatewayDefault = "gateway_default"
	// DefaultGatewayCount: mặc định 3 IP đầu (sau network) là gateway.
	DefaultGatewayCount = 3
	MaxGatewayCount     = 16
)

// GetGatewayDefault trả về số IP đầu được chọn làm gateway khi tạo subnet mới (0 = không tự đặt).
func GetGatewayDefault(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, keyGatewayDefault).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultGatewayCount, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > MaxGatewayCount {
		return DefaultGatewayCount, nil
	}
	return n, nil
}

// SetGatewayDefault đổi số IP đầu làm gateway mặc định (Quản trị). Ghi history.
func SetGatewayDefault(ctx context.Context, d *db.DB, actor audit.Actor, n int) (int, error) {
	if n < 0 || n > MaxGatewayCount {
		return 0, ruleErr("Số gateway mặc định phải từ 0 đến %d", MaxGatewayCount)
	}
	err := inTx(ctx, d, func(tx *sql.Tx) error {
		old, err := GetGatewayDefault(ctx, tx)
		if err != nil {
			return err
		}
		if old == n {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO app_settings(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, keyGatewayDefault, strconv.Itoa(n)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			Actor: actor, ObjectType: "settings", Action: "Đổi số gateway mặc định",
			Old: map[string]any{"số IP đầu làm gateway": old}, New: map[string]any{"số IP đầu làm gateway": n},
		})
	})
	return n, err
}
