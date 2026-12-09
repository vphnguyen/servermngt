package domain

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"sort"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// MaxAssign là số IP tối đa cấp trong một lần.
const MaxAssign = 256

var linkLabel = map[string]string{
	"Unlinked": "chưa gắn switch",
	"Anycast":  "Anycast",
	"Parent":   "dải mẹ",
}

// usedAddrs: mọi địa chỉ đã cấp trong hệ thống (address là UNIQUE toàn bảng).
func usedAddrs(ctx context.Context, q Querier) (map[netip.Addr]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT address FROM ips`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[netip.Addr]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		if a, ok := ParseIPv4(s); ok {
			used[a] = true
		}
	}
	return used, rows.Err()
}

// RangeOption là một range server được phép lấy IP.
type RangeOption struct {
	ID         int64   `json:"id"`
	CIDR       string  `json:"cidr"`
	Kind       string  `json:"kind"`
	VLAN       *string `json:"vlan"`
	Zone       *string `json:"zone"`
	Cluster    string  `json:"cluster"`
	Gateway    *string `json:"gateway"`
	Status     *string `json:"status"`
	Purpose    *string `json:"purpose"`
	FreeCount  int     `json:"freeCount"`
	Suggestion string  `json:"suggestion"` // IP trống đầu tiên, "" nếu đã hết
}

// IPOptions: các cụm server đang cắm vào và các range được phép cấp IP.
type IPOptions struct {
	Clusters []string      `json:"clusters"`
	Ranges   []RangeOption `json:"ranges"`
}

// IPOptionsFor liệt kê range cấp được IP cho server: range gắn với cụm (link=Cluster),
// cụm đó có switch đang cắm với server (quy tắc 1), range chưa "Không còn dùng".
func IPOptionsFor(ctx context.Context, q Querier, serverID int64) (IPOptions, error) {
	if n, err := queryInt(ctx, q, `SELECT count(*) FROM servers WHERE id = ?`, serverID); err != nil {
		return IPOptions{}, err
	} else if n == 0 {
		return IPOptions{}, ErrNotFound
	}
	clusters, err := connectedClusters(ctx, q, serverID)
	if err != nil {
		return IPOptions{}, err
	}
	opts := IPOptions{Clusters: []string{}, Ranges: []RangeOption{}}
	for _, name := range clusters {
		opts.Clusters = append(opts.Clusters, name)
	}
	sort.Strings(opts.Clusters)

	used, err := usedAddrs(ctx, q)
	if err != nil {
		return IPOptions{}, err
	}

	rows, err := q.QueryContext(ctx, `
SELECT r.id, r.cidr, r.kind, `+vlanLabelSQL+`, z.name, r.cluster_id, cl.name, r.gateway, r.status, r.purpose
  FROM ip_ranges r
  JOIN switch_clusters cl ON cl.id = r.cluster_id
  LEFT JOIN zones z ON z.id = r.zone_id`+vlanJoinSQL+`
 WHERE r.link = 'Cluster' AND coalesce(r.status, '') <> 'Không còn dùng'
 ORDER BY r.kind, r.cidr`)
	if err != nil {
		return IPOptions{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var o RangeOption
		var clusterID int64
		if err := rows.Scan(&o.ID, &o.CIDR, &o.Kind, &o.VLAN, &o.Zone, &clusterID, &o.Cluster,
			&o.Gateway, &o.Status, &o.Purpose); err != nil {
			return IPOptions{}, err
		}
		if _, ok := clusters[clusterID]; !ok {
			continue
		}
		r, err := ParseRange(o.CIDR, deref(o.Gateway))
		if err != nil {
			continue // range lỗi dữ liệu: không đưa ra để chọn
		}
		o.FreeCount = r.FreeCount(used)
		if free := r.FreeAddrs(used, 1); len(free) > 0 {
			o.Suggestion = free[0].String()
		}
		opts.Ranges = append(opts.Ranges, o)
	}
	return opts, rows.Err()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// AssignRequest: cấp IP từ một range. Address rỗng → lấy Count IP trống đầu tiên.
type AssignRequest struct {
	RangeID int64  `json:"rangeId"`
	Address string `json:"address"`
	Count   int    `json:"count"`
}

// AssignIPs cấp IP cho server theo quy tắc 1, 2, 3. Trả về các địa chỉ đã cấp.
func AssignIPs(ctx context.Context, d *db.DB, actor audit.Actor, serverID int64, req AssignRequest) (out []string, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { out, err = assignIPs(ctx, tx, actor, serverID, req); return err })
	return out, err
}

func assignIPs(ctx context.Context, tx *sql.Tx, actor audit.Actor, serverID int64, req AssignRequest) ([]string, error) {
	srv, err := loadServerForWrite(ctx, tx, serverID)
	if err != nil {
		return nil, err
	}
	if srv.Retired {
		return nil, ruleErr("Server đã thu hồi, không gán IP được")
	}

	var (
		cidr, link      string
		gateway, status sql.NullString
		clusterID       sql.NullInt64
		clusterName     sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
SELECT r.cidr, r.gateway, r.link, r.cluster_id, cl.name, r.status
  FROM ip_ranges r LEFT JOIN switch_clusters cl ON cl.id = r.cluster_id
 WHERE r.id = ?`, req.RangeID).Scan(&cidr, &gateway, &link, &clusterID, &clusterName, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ruleErr("Range không tồn tại")
	}
	if err != nil {
		return nil, err
	}

	// Quy tắc 2: range chưa gắn switch / Anycast / dải mẹ không cấp IP.
	if link != "Cluster" {
		return nil, ruleErr("Range %s là range %s, không cấp IP. Chỉ range gắn với cụm switch mới cấp IP", cidr, linkLabel[link])
	}
	if status.String == "Không còn dùng" {
		return nil, ruleErr("Range %s đã \"Không còn dùng\", không cấp IP", cidr)
	}
	// Quy tắc 1: server phải đang cắm vào switch thuộc cụm của range.
	clusters, err := connectedClusters(ctx, tx, serverID)
	if err != nil {
		return nil, err
	}
	if _, ok := clusters[clusterID.Int64]; !ok {
		return nil, ruleErr("Server chưa cắm vào switch nào thuộc cụm %s nên không gán được IP trong range %s", clusterName.String, cidr)
	}

	r, err := ParseRange(cidr, gateway.String)
	if err != nil {
		return nil, ruleErr("Range %s lỗi dữ liệu: %v", cidr, err)
	}
	used, err := usedAddrs(ctx, tx)
	if err != nil {
		return nil, err
	}

	var addrs []netip.Addr
	if s := strings.TrimSpace(req.Address); s != "" {
		if req.Count > 1 {
			return nil, ruleErr("Chỉ nhập địa chỉ cụ thể khi cấp 1 IP")
		}
		a, ok := ParseIPv4(s)
		if !ok {
			return nil, ruleErr("Địa chỉ IP không hợp lệ: %s", s)
		}
		if !r.Contains(a) {
			return nil, ruleErr("%s không thuộc range %s", a, cidr)
		}
		if r.Reserved(a) {
			return nil, ruleErr("%s là địa chỉ giữ chỗ (network, gateway hoặc broadcast)", a)
		}
		if used[a] {
			return nil, ruleErr("%s đã được cấp %s", a, addrHolder(ctx, tx, a.String()))
		}
		addrs = []netip.Addr{a}
	} else {
		n := req.Count
		if n == 0 {
			n = 1
		}
		if n < 1 || n > MaxAssign {
			return nil, ruleErr("Số IP cần cấp phải từ 1 đến %d", MaxAssign)
		}
		addrs = r.FreeAddrs(used, n)
		if len(addrs) < n {
			return nil, ruleErr("Range %s chỉ còn %d IP trống, không đủ %d", cidr, len(addrs), n)
		}
	}

	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ips(address, range_id, server_id) VALUES (?, ?, ?)`,
			a.String(), req.RangeID, serverID); err != nil {
			return nil, err
		}
		out = append(out, a.String())
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &serverID,
		Action: "Gán IP", New: map[string]any{"IP": out, "range": cidr},
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// ReleaseIP gỡ một IP khỏi server và ghi lịch sử.
func ReleaseIP(ctx context.Context, d *db.DB, actor audit.Actor, serverID, ipID int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var address, cidr string
	var warning sql.NullString
	err = tx.QueryRowContext(ctx, `
SELECT i.address, r.cidr, i.warning FROM ips i JOIN ip_ranges r ON r.id = i.range_id
 WHERE i.id = ? AND i.server_id = ?`, ipID, serverID).Scan(&address, &cidr, &warning)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ips WHERE id = ?`, ipID); err != nil {
		return err
	}
	old := map[string]any{"IP": address, "range": cidr}
	if warning.Valid {
		old["cảnh báo"] = warning.String
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &serverID,
		Action: "Gỡ IP", Old: old,
	}); err != nil {
		return err
	}
	return tx.Commit()
}
