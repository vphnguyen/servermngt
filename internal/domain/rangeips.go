package domain

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// MaxGridBits: range từ /22 trở xuống (≤ 1024 địa chỉ) mới vẽ lưới ô IP.
const MaxGridBits = 22

// RangeIP là một IP đã cấp trong range: gán cho server (ServerID) hoặc không gắn server.
type RangeIP struct {
	ID       int64   `json:"id"`
	Address  string  `json:"address"`
	ServerID *int64  `json:"serverId"`
	Serial   *string `json:"serial"`
	Retired  bool    `json:"retired"`
	Status   string  `json:"status"`
	MAC      *string `json:"mac"`
	Owner    *string `json:"owner"`
	Hostname *string `json:"hostname"`
	Note     *string `json:"note"`
	Warning  *string `json:"warning"`
}

// RangeIPs là dữ liệu vẽ lưới ô IP của một range.
type RangeIPs struct {
	ID         int64     `json:"id"`
	CIDR       string    `json:"cidr"`
	Network    string    `json:"network"`
	Broadcast  string    `json:"broadcast"`
	Gateways   []string  `json:"gateways"` // gateway nằm trong range (giữ chỗ), xếp tăng dần; Anycast: rỗng
	Anycast    bool      `json:"anycast"`  // Anycast: không giữ chỗ network / gateway / broadcast
	Size       int       `json:"size"`
	Assignable bool      `json:"assignable"` // cấp IP cho server được
	FreeIPs    bool      `json:"freeIps"`    // thêm IP không gắn server được (gắn cụm hoặc Anycast)
	Grid       bool      `json:"grid"`       // false: range quá lớn để vẽ lưới, chỉ có danh sách IP đã cấp
	IPs        []RangeIP `json:"ips"`        // xếp theo địa chỉ
}

// GetRangeIPs trả về các IP đã cấp trong range id.
func GetRangeIPs(ctx context.Context, q Querier, id int64) (RangeIPs, error) {
	all, err := ListRanges(ctx, q)
	if err != nil {
		return RangeIPs{}, err
	}
	var row *RangeRow
	for i := range all {
		if all[i].ID == id {
			row = &all[i]
		}
	}
	if row == nil {
		return RangeIPs{}, ErrNotFound
	}
	gw := ""
	if row.Gateway != nil {
		gw = *row.Gateway
	}
	pr, err := ParseRange(row.CIDR, gw)
	if err != nil {
		return RangeIPs{}, ruleErr("Range có CIDR/gateway không hợp lệ: %v", err)
	}
	pr.Anycast = row.Link == "Anycast"
	out := RangeIPs{
		ID: id, CIDR: pr.Prefix.String(), Network: pr.Network().String(), Broadcast: pr.Broadcast().String(),
		Size: row.Size, Assignable: row.Assignable,
		FreeIPs: (row.Link == "Cluster" || row.Link == "Anycast") && (row.Status == nil || *row.Status != "Không còn dùng"),
		Grid:    pr.Prefix.Bits() >= MaxGridBits, IPs: []RangeIP{}, Gateways: []string{}, Anycast: pr.Anycast,
	}
	for _, g := range pr.Gateways {
		if pr.IsGateway(g) && pr.Contains(g) {
			out.Gateways = append(out.Gateways, g.String())
		}
	}
	rows, err := q.QueryContext(ctx, `
SELECT i.id, i.address, s.id, s.serial, s.id IS NOT NULL AND (s.rack_id IS NULL OR coalesce(s.manual_status, '') = 'Thu hồi'),
       i.status, i.mac, i.owner, i.hostname, i.note, i.warning
  FROM ips i LEFT JOIN servers s ON s.id = i.server_id
 WHERE i.range_id = ?`, id)
	if err != nil {
		return RangeIPs{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var ip RangeIP
		if err := rows.Scan(&ip.ID, &ip.Address, &ip.ServerID, &ip.Serial, &ip.Retired,
			&ip.Status, &ip.MAC, &ip.Owner, &ip.Hostname, &ip.Note, &ip.Warning); err != nil {
			return RangeIPs{}, err
		}
		out.IPs = append(out.IPs, ip)
	}
	if err := rows.Err(); err != nil {
		return RangeIPs{}, err
	}
	sort.Slice(out.IPs, func(a, b int) bool { return addrLessStr(out.IPs[a].Address, out.IPs[b].Address) })
	return out, nil
}

// ---------- Danh sách "cần chuẩn hóa" ----------

// Issue là một mục cần xử lý sau lần import Excel đầu tiên.
type Issue struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Target     string  `json:"target"`
	Detail     string  `json:"detail"`
	Todo       *string `json:"todo"`
	ResolvedAt *string `json:"resolvedAt"` // UTC 'YYYY-MM-DD HH:MM:SS'
	ResolvedBy *string `json:"resolvedBy"`
}

// ListIssues trả về mọi mục, chưa xử lý trước.
func ListIssues(ctx context.Context, q Querier) ([]Issue, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, kind, target, detail, todo, resolved_at, resolved_by FROM pending_issues
 ORDER BY resolved_at IS NOT NULL, kind, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Issue{}
	for rows.Next() {
		var it Issue
		if err := rows.Scan(&it.ID, &it.Kind, &it.Target, &it.Detail, &it.Todo, &it.ResolvedAt, &it.ResolvedBy); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// CountOpenIssues đếm mục chưa xử lý.
func CountOpenIssues(ctx context.Context, q Querier) (int, error) {
	return queryInt(ctx, q, `SELECT count(*) FROM pending_issues WHERE resolved_at IS NULL`)
}

// IssueCreate là dữ liệu thêm tay một mục cần xử lý.
type IssueCreate struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Detail string `json:"detail"`
	Todo   string `json:"todo"`
}

// CreateIssue thêm tay một mục cần xử lý (Vận hành). Ghi lịch sử.
func CreateIssue(ctx context.Context, d *db.DB, actor audit.Actor, in IssueCreate) (Issue, error) {
	in.Kind, in.Target = strings.TrimSpace(in.Kind), strings.TrimSpace(in.Target)
	in.Detail, in.Todo = strings.TrimSpace(in.Detail), strings.TrimSpace(in.Todo)
	switch {
	case in.Kind == "":
		return Issue{}, ruleErr("Nhập loại (ví dụ: Server, Subnet, Dây…)")
	case in.Target == "":
		return Issue{}, ruleErr("Nhập đối tượng (serial, CIDR, tên switch…)")
	case in.Detail == "":
		return Issue{}, ruleErr("Nhập nội dung cần xử lý")
	}
	for _, f := range []string{in.Kind, in.Target, in.Detail, in.Todo} {
		if len([]rune(f)) > 1000 {
			return Issue{}, ruleErr("Mỗi ô tối đa 1000 ký tự")
		}
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO pending_issues(kind, target, detail, todo) VALUES (?, ?, ?, ?)`,
		in.Kind, in.Target, in.Detail, nullStr(in.Todo))
	if err != nil {
		return Issue{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Issue{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "issue", ObjectID: &id, Action: "Thêm mục cần chuẩn hóa",
		New: map[string]any{"loại": in.Kind, "mục": in.Target, "nội dung": in.Detail, "cần làm": in.Todo}}); err != nil {
		return Issue{}, err
	}
	if err := tx.Commit(); err != nil {
		return Issue{}, err
	}
	it := Issue{ID: id, Kind: in.Kind, Target: in.Target, Detail: in.Detail}
	if in.Todo != "" {
		it.Todo = &in.Todo
	}
	return it, nil
}

// ResolveIssue đánh dấu đã xử lý / mở lại một mục (Vận hành). Ghi lịch sử.
func ResolveIssue(ctx context.Context, d *db.DB, actor audit.Actor, id int64, resolved bool) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var target string
	var at sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT target, resolved_at FROM pending_issues WHERE id = ?`, id).Scan(&target, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if at.Valid == resolved {
		return nil
	}
	action := "Mở lại mục cần chuẩn hóa"
	var when, by any
	if resolved {
		action = "Đã xử lý mục cần chuẩn hóa"
		when, by = time.Now().UTC().Format("2006-01-02 15:04:05"), actor.Name
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pending_issues SET resolved_at = ?, resolved_by = ? WHERE id = ?`, when, by, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "issue", ObjectID: &id, Action: action, New: map[string]any{"mục": target}}); err != nil {
		return err
	}
	return tx.Commit()
}
