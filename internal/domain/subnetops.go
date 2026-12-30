package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Thao tác subnet kiểu phpIPAM (quyết định 2026-12-04): tìm khối trống, chia (Split), đổi mask (Resize),
// xóa subnet kèm subnet con + IP (Quản trị). Mọi thao tác ghi có xem trước; bị chặn thì không lưu.

// subnetRef là một subnet đọc trong transaction.
type subnetRef struct {
	id       int64
	prefix   netip.Prefix
	parentID sql.NullInt64
	link     string
	gateway  string
	children int
}

// master: subnet chứa subnet khác (Master Subnet hoặc đã có subnet con).
func (s subnetRef) master() bool { return s.link == "Parent" || s.children > 0 }

func loadSubnets(ctx context.Context, q Querier) ([]subnetRef, error) {
	rows, err := q.QueryContext(ctx, `
SELECT r.id, r.cidr, r.parent_id, r.link, coalesce(r.gateway, ''),
       (SELECT count(*) FROM ip_ranges c WHERE c.parent_id = r.id)
  FROM ip_ranges r`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []subnetRef
	for rows.Next() {
		var s subnetRef
		var cidr string
		if err := rows.Scan(&s.id, &cidr, &s.parentID, &s.link, &s.gateway, &s.children); err != nil {
			return nil, err
		}
		p, err := netip.ParsePrefix(cidr)
		if err != nil || !p.Addr().Is4() {
			continue // dữ liệu lỗi: bỏ qua
		}
		s.prefix = p.Masked()
		out = append(out, s)
	}
	return out, rows.Err()
}

func prefixLast(p netip.Prefix) uint32 {
	return toU32(p.Addr()) | uint32(uint64(1)<<(32-p.Bits())-1)
}

// ---------- Find subnet ----------

// FindSubnetReq: tìm khối /Bits còn trống trong khoảng First–Last, tối đa Max kết quả.
type FindSubnetReq struct {
	First string `json:"first"`
	Last  string `json:"last"`
	Bits  int    `json:"bits"`
	Max   int    `json:"max"`
}

// FreeSubnet là một khối còn trống, kèm Master Subnet nhỏ nhất chứa nó ("" nếu không có).
type FreeSubnet struct {
	CIDR   string `json:"cidr"`
	Master string `json:"master"`
}

// MaxFindResults là số kết quả tối đa của một lần tìm.
const MaxFindResults = 500

// FindFreeSubnets: khối trống = không chồng lên subnet nào, trừ Master Subnet chứa trọn nó.
func FindFreeSubnets(ctx context.Context, q Querier, req FindSubnetReq) ([]FreeSubnet, error) {
	first, ok1 := ParseIPv4(req.First)
	last, ok2 := ParseIPv4(req.Last)
	if !ok1 || !ok2 {
		return nil, ruleErr("Nhập IP đầu và IP cuối (IPv4)")
	}
	if last.Less(first) {
		return nil, ruleErr("IP cuối phải lớn hơn IP đầu")
	}
	if req.Bits < 8 || req.Bits > 32 {
		return nil, ruleErr("Mask phải từ /8 đến /32")
	}
	if req.Max <= 0 {
		req.Max = 20
	}
	if req.Max > MaxFindResults {
		req.Max = MaxFindResults
	}
	subs, err := loadSubnets(ctx, q)
	if err != nil {
		return nil, err
	}
	size := uint64(1) << (32 - req.Bits)
	lo, hi := uint64(toU32(first)), uint64(toU32(last))
	start := (lo + size - 1) / size * size // căn lên theo kích thước khối
	out := []FreeSubnet{}
	for steps := 0; start+size-1 <= hi && len(out) < req.Max && steps < 1_000_000; steps++ {
		block := netip.PrefixFrom(fromU32(uint32(start)), req.Bits)
		next := start + size
		var master *subnetRef
		free := true
		for i := range subs {
			s := &subs[i]
			if !s.prefix.Overlaps(block) {
				continue
			}
			if s.prefix.Bits() < req.Bits && s.master() {
				if master == nil || s.prefix.Bits() > master.prefix.Bits() {
					master = s
				}
				continue
			}
			free = false
			// Nhảy qua hết subnet đang chiếm, căn lên theo kích thước khối.
			if end := uint64(prefixLast(s.prefix)) + 1; end > next {
				next = (end + size - 1) / size * size
			}
		}
		if free {
			f := FreeSubnet{CIDR: block.String()}
			if master != nil {
				f.Master = master.prefix.String()
			}
			out = append(out, f)
		}
		start = next
	}
	return out, nil
}

// ---------- Split ----------

// SplitReq: chia subnet thành các subnet /Bits. Group: giữ subnet cũ làm Master Subnet chứa các subnet mới;
// không Group: thay subnet cũ bằng các subnet mới (cùng subnet mẹ). Prefix: tiền tố mục đích "Prefix-1", "Prefix-2"…
type SplitReq struct {
	Bits   int    `json:"bits"`
	Group  bool   `json:"group"`
	Prefix string `json:"prefix"`
}

// MaxSplit là số subnet tối đa sinh ra từ một lần chia.
const MaxSplit = 256

// SubnetOpResult là kết quả xem trước / lưu của Split, Resize, Delete.
type SubnetOpResult struct {
	Subnets  []string `json:"subnets"`  // subnet tạo mới (Split), CIDR mới (Resize), subnet bị xóa (Delete)
	IPs      int      `json:"ips"`      // số IP được chuyển (Split) / bị xóa (Delete)
	ServerIP int      `json:"serverIp"` // trong đó IP đang gán cho server
	Servers  []string `json:"servers"`  // serial server mất IP (Delete)
	Blocks   []string `json:"blocks"`   // lý do chặn; có thì không lưu
}

func newOpResult() SubnetOpResult {
	return SubnetOpResult{Subnets: []string{}, Servers: []string{}, Blocks: []string{}}
}

// runSubnetOp chạy apply trong transaction; xem trước thì rollback; bị chặn thì không lưu.
func runSubnetOp(ctx context.Context, d *db.DB, commit bool, apply func(tx *sql.Tx, res *SubnetOpResult) error) (SubnetOpResult, error) {
	res := newOpResult()
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	if err := apply(tx, &res); err != nil {
		return res, err
	}
	if !commit {
		return res, nil
	}
	if len(res.Blocks) > 0 {
		return res, ruleErr("Không lưu được: %s", strings.Join(res.Blocks, "; "))
	}
	return res, tx.Commit()
}

type subnetRow struct {
	subnetRef
	cidr                      string
	kind                      string
	zoneID, vlanID, clusterID sql.NullInt64
	status, purpose, ticket   sql.NullString
	note                      sql.NullString
}

func loadSubnetRow(ctx context.Context, tx *sql.Tx, id int64) (subnetRow, error) {
	var r subnetRow
	var gw sql.NullString
	err := tx.QueryRowContext(ctx, `
SELECT id, cidr, parent_id, link, gateway, kind, zone_id, vlan_id, cluster_id, status, purpose, ticket, note,
       (SELECT count(*) FROM ip_ranges c WHERE c.parent_id = ip_ranges.id)
  FROM ip_ranges WHERE id = ?`, id).Scan(&r.id, &r.cidr, &r.parentID, &r.link, &gw, &r.kind, &r.zoneID, &r.vlanID,
		&r.clusterID, &r.status, &r.purpose, &r.ticket, &r.note, &r.children)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	r.gateway = gw.String
	p, err := netip.ParsePrefix(r.cidr)
	if err != nil || !p.Addr().Is4() {
		return r, ruleErr("Subnet %s lỗi dữ liệu CIDR", r.cidr)
	}
	r.prefix = p.Masked()
	return r, nil
}

type ipAt struct {
	id     int64
	addr   netip.Addr
	server sql.NullString // serial nếu gán cho server
}

func ipsOfRanges(ctx context.Context, tx *sql.Tx, ids []int64) ([]ipAt, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := tx.QueryContext(ctx, `SELECT i.id, i.address, s.serial FROM ips i LEFT JOIN servers s ON s.id = i.server_id
 WHERE i.range_id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ipAt
	for rows.Next() {
		var ip ipAt
		var a string
		if err := rows.Scan(&ip.id, &a, &ip.server); err != nil {
			return nil, err
		}
		ip.addr, _ = ParseIPv4(a)
		out = append(out, ip)
	}
	return out, rows.Err()
}

func ipLabel(ip ipAt) string {
	if ip.server.Valid {
		return fmt.Sprintf("%s (server %s)", ip.addr, ip.server.String)
	}
	return ip.addr.String()
}

// PreviewSplitRange / SplitRange chia một subnet chưa có subnet con (Vận hành).
func PreviewSplitRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SplitReq) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, false, func(tx *sql.Tx, res *SubnetOpResult) error { return splitRange(ctx, tx, actor, id, req, res) })
}

func SplitRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req SplitReq) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, true, func(tx *sql.Tx, res *SubnetOpResult) error { return splitRange(ctx, tx, actor, id, req, res) })
}

func splitRange(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req SplitReq, res *SubnetOpResult) error {
	r, err := loadSubnetRow(ctx, tx, id)
	if err != nil {
		return err
	}
	req.Prefix = strings.TrimSpace(req.Prefix)
	if len([]rune(req.Prefix)) > 100 {
		return ruleErr("Tiền tố tối đa 100 ký tự")
	}
	if r.children > 0 {
		return ruleErr("Subnet %s đã có subnet con: chỉ chia subnet chưa có subnet con", r.prefix)
	}
	if req.Group && r.parentID.Valid { // cây range chỉ 1 cấp (quyết định 2026-12-29)
		return ruleErr("Subnet %s đã là subnet con: chỉ giữ làm Master Subnet khi subnet ở cấp gốc (bỏ chọn \"Giữ làm Master Subnet\")", r.prefix)
	}
	if req.Bits <= r.prefix.Bits() || req.Bits > 30 {
		return ruleErr("Mask mới phải lớn hơn /%d và không quá /30", r.prefix.Bits())
	}
	n := 1 << (req.Bits - r.prefix.Bits())
	if n > MaxSplit {
		return ruleErr("Chia thành %d subnet là quá nhiều (tối đa %d): chọn mask nhỏ hơn", n, MaxSplit)
	}
	size := uint32(1) << (32 - req.Bits)
	base := toU32(r.prefix.Addr())
	parts := make([]IPRange, n)
	for i := range parts {
		parts[i] = IPRange{Prefix: netip.PrefixFrom(fromU32(base+uint32(i)*size), req.Bits), Anycast: r.link == "Anycast"}
	}
	partOf := func(a netip.Addr) int { return int((toU32(a) - base) / size) }

	// Gateway cũ thuộc subnet mới nào thì làm gateway của subnet đó; không được là network/broadcast mới.
	gws, _ := ParseGateways(r.gateway)
	for _, gw := range gws {
		if !r.prefix.Contains(gw) {
			continue
		}
		k := partOf(gw)
		if !parts[k].Anycast && (gw == parts[k].Network() || gw == parts[k].Broadcast()) {
			res.Blocks = append(res.Blocks, fmt.Sprintf("Gateway %s sẽ thành địa chỉ network/broadcast của %s", gw, parts[k].Prefix))
		} else {
			parts[k].Gateways = append(parts[k].Gateways, gw)
		}
	}
	ips, err := ipsOfRanges(ctx, tx, []int64{id})
	if err != nil {
		return err
	}
	for _, ip := range ips {
		k := partOf(ip.addr)
		if k < 0 || k >= n || !parts[k].Prefix.Contains(ip.addr) {
			continue
		}
		if parts[k].Reserved(ip.addr) {
			res.Blocks = append(res.Blocks, fmt.Sprintf("IP %s sẽ thành địa chỉ giữ chỗ (network/gateway/broadcast) của %s", ipLabel(ip), parts[k].Prefix))
		}
		if ip.server.Valid {
			res.ServerIP++
		}
	}
	res.IPs = len(ips)
	for _, p := range parts {
		res.Subnets = append(res.Subnets, p.Prefix.String())
	}
	if len(res.Blocks) > 0 {
		return nil
	}

	link, cluster := r.link, r.clusterID
	if link == "Parent" { // chia Master Subnet trống: subnet mới chưa gắn switch
		link, cluster = "Unlinked", sql.NullInt64{}
	}
	parentID := r.parentID
	if req.Group {
		parentID = sql.NullInt64{Int64: id, Valid: true}
	} else {
		// Đổi CIDR subnet cũ để chỗ cho subnet mới (cidr là UNIQUE), xóa sau khi chuyển IP.
		if _, err := tx.ExecContext(ctx, `UPDATE ip_ranges SET cidr = cidr || '#split' WHERE id = ?`, id); err != nil {
			return err
		}
	}
	newIDs := make([]int64, n)
	for i, p := range parts {
		purpose := r.purpose
		if req.Prefix != "" {
			purpose = sql.NullString{String: fmt.Sprintf("%s-%d", req.Prefix, i+1), Valid: true}
		}
		var gw any
		if len(p.Gateways) > 0 {
			gw = FormatGateways(p.Gateways)
		}
		rs, err := tx.ExecContext(ctx, `
INSERT INTO ip_ranges(cidr, parent_id, kind, zone_id, vlan_id, link, cluster_id, gateway, status, purpose, ticket, note, created_on)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.Prefix.String(), parentID, r.kind, r.zoneID, r.vlanID, link, cluster, gw, r.status, purpose, r.ticket, r.note, Today())
		if err != nil {
			return err
		}
		if newIDs[i], err = rs.LastInsertId(); err != nil {
			return err
		}
	}
	for _, ip := range ips {
		if _, err := tx.ExecContext(ctx, `UPDATE ips SET range_id = ? WHERE id = ?`, newIDs[partOf(ip.addr)], ip.id); err != nil {
			return err
		}
	}
	for i, p := range parts {
		nid := newIDs[i]
		if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &nid, Action: "Thêm subnet (chia)",
			New: map[string]any{"subnet": p.Prefix.String(), "chia từ": r.prefix.String()}}); err != nil {
			return err
		}
	}
	entry := audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &id, Action: "Chia subnet",
		Old: map[string]any{"subnet": r.prefix.String()},
		New: map[string]any{"thành": res.Subnets, "IP chuyển": len(ips), "giữ làm Master Subnet": req.Group}}
	if err := audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	if req.Group {
		_, err = tx.ExecContext(ctx, `UPDATE ip_ranges SET link = 'Parent', cluster_id = NULL, gateway = NULL WHERE id = ?`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM ip_ranges WHERE id = ?`, id)
	}
	return err
}

// ---------- Resize ----------

// ResizeReq: đổi mask của subnet; địa chỉ đầu tự căn theo mask mới (ví dụ 10.0.1.0/24 → /23 = 10.0.0.0/23).
type ResizeReq struct {
	Bits int `json:"bits"`
}

// PreviewResizeRange / ResizeRange đổi mask subnet (Vận hành). Chặn khi: IP / subnet con / gateway rơi ra ngoài
// hoặc thành địa chỉ giữ chỗ (quy tắc 5), vượt khỏi subnet mẹ, chồng lên subnet khác.
func PreviewResizeRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req ResizeReq) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, false, func(tx *sql.Tx, res *SubnetOpResult) error { return resizeRange(ctx, tx, actor, id, req, res) })
}

func ResizeRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req ResizeReq) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, true, func(tx *sql.Tx, res *SubnetOpResult) error { return resizeRange(ctx, tx, actor, id, req, res) })
}

func resizeRange(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req ResizeReq, res *SubnetOpResult) error {
	r, err := loadSubnetRow(ctx, tx, id)
	if err != nil {
		return err
	}
	if req.Bits < 8 || req.Bits > 32 {
		return ruleErr("Mask phải từ /8 đến /32")
	}
	if req.Bits == r.prefix.Bits() {
		return ruleErr("Mask mới giống mask hiện tại")
	}
	np := netip.PrefixFrom(r.prefix.Addr(), req.Bits).Masked()
	res.Subnets = []string{np.String()}
	nr := IPRange{Prefix: np, Anycast: r.link == "Anycast"}
	nr.Gateways, _ = ParseGateways(r.gateway)
	for _, gw := range nr.Gateways {
		if !np.Contains(gw) || (!nr.Anycast && (gw == nr.Network() || gw == nr.Broadcast())) {
			res.Blocks = append(res.Blocks, fmt.Sprintf("Gateway %s nằm ngoài %s hoặc thành network/broadcast", gw, np))
		}
	}

	subs, err := loadSubnets(ctx, tx)
	if err != nil {
		return err
	}
	byID := map[int64]subnetRef{}
	for _, s := range subs {
		byID[s.id] = s
	}
	ancestors, descendants := map[int64]bool{}, map[int64]bool{}
	for p := r.parentID; p.Valid; {
		ancestors[p.Int64] = true
		ps, ok := byID[p.Int64]
		if !ok || ancestors[ps.parentID.Int64] {
			break
		}
		p = ps.parentID
	}
	var walk func(int64)
	walk = func(pid int64) {
		for _, s := range subs {
			if s.parentID.Valid && s.parentID.Int64 == pid && !descendants[s.id] {
				descendants[s.id] = true
				walk(s.id)
			}
		}
	}
	walk(id)

	if r.parentID.Valid {
		if ps, ok := byID[r.parentID.Int64]; ok && !(ps.prefix.Bits() < np.Bits() && ps.prefix.Contains(np.Addr())) {
			res.Blocks = append(res.Blocks, fmt.Sprintf("%s vượt ra ngoài Master Subnet %s", np, ps.prefix))
		}
	}
	for _, s := range subs {
		if s.id == id || !s.prefix.Overlaps(np) {
			continue
		}
		switch {
		case ancestors[s.id]:
		case descendants[s.id]:
			if !(np.Bits() <= s.prefix.Bits() && np.Contains(s.prefix.Addr())) {
				res.Blocks = append(res.Blocks, fmt.Sprintf("Subnet con %s nằm ngoài %s", s.prefix, np))
			}
		default:
			res.Blocks = append(res.Blocks, fmt.Sprintf("%s chồng lên subnet %s", np, s.prefix))
		}
	}
	ips, err := ipsOfRanges(ctx, tx, []int64{id})
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if !np.Contains(ip.addr) {
			res.Blocks = append(res.Blocks, fmt.Sprintf("IP %s nằm ngoài %s", ipLabel(ip), np))
		} else if ip.addr == nr.Network() || ip.addr == nr.Broadcast() {
			res.Blocks = append(res.Blocks, fmt.Sprintf("IP %s sẽ thành địa chỉ network/broadcast", ipLabel(ip)))
		}
	}
	res.IPs = len(ips)
	if len(res.Blocks) > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ip_ranges SET cidr = ? WHERE id = ?`, np.String(), id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &id, Action: "Đổi mask subnet",
		Old: map[string]any{"subnet": r.prefix.String()}, New: map[string]any{"subnet": np.String()}})
}

// ---------- Delete ----------

// PreviewDeleteRange / DeleteRange xóa subnet cùng mọi subnet con và IP bên trong (Quản trị).
// Thay quy tắc 5 cho thao tác xóa (quyết định 2026-12-03); IP của server bị gỡ được ghi vào lịch sử server.
func PreviewDeleteRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, false, func(tx *sql.Tx, res *SubnetOpResult) error { return deleteRange(ctx, tx, actor, id, res) })
}

func DeleteRange(ctx context.Context, d *db.DB, actor audit.Actor, id int64) (SubnetOpResult, error) {
	return runSubnetOp(ctx, d, true, func(tx *sql.Tx, res *SubnetOpResult) error { return deleteRange(ctx, tx, actor, id, res) })
}

func deleteRange(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, res *SubnetOpResult) error {
	r, err := loadSubnetRow(ctx, tx, id)
	if err != nil {
		return err
	}
	// Subnet và mọi subnet con, sâu nhất trước (xóa theo thứ tự này để không vướng khóa ngoại parent_id).
	rows, err := tx.QueryContext(ctx, `
WITH RECURSIVE t(id, cidr, depth) AS (
  SELECT id, cidr, 0 FROM ip_ranges WHERE id = ?
  UNION ALL SELECT c.id, c.cidr, t.depth + 1 FROM ip_ranges c JOIN t ON c.parent_id = t.id WHERE t.depth < 64
) SELECT id, cidr FROM t ORDER BY depth DESC, id`, id)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var rid int64
		var cidr string
		if err := rows.Scan(&rid, &cidr); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, rid)
		res.Subnets = append(res.Subnets, cidr)
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	ips, err := ipsOfRanges(ctx, tx, ids)
	if err != nil {
		return err
	}
	res.IPs = len(ips)
	byServer := map[string][]string{}
	for _, ip := range ips {
		if ip.server.Valid {
			res.ServerIP++
			byServer[ip.server.String] = append(byServer[ip.server.String], ip.addr.String())
		}
	}
	for s := range byServer {
		res.Servers = append(res.Servers, s)
	}
	sort.Strings(res.Servers)

	// Lịch sử server: IP bị gỡ do xóa subnet (ghi trước khi xóa).
	for serial, addrs := range byServer {
		var sid int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM servers WHERE serial = ?`, serial).Scan(&sid); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "server", ObjectID: &sid, Action: "Gỡ IP (xóa subnet)",
			Old: map[string]any{"IP": addrs, "subnet": r.prefix.String()}}); err != nil {
			return err
		}
	}
	for _, rid := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ips WHERE range_id = ?`, rid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ip_ranges WHERE id = ?`, rid); err != nil {
			return err
		}
	}
	return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &id, Action: "Xóa subnet",
		Old: map[string]any{"subnet": r.prefix.String(), "subnet con": len(ids) - 1, "IP": len(ips), "server mất IP": res.Servers}})
}
