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
	AssigneeID *int64  `json:"assigneeId"` // người được giao (nil = chưa giao)
	Assignee   *string `json:"assignee"`   // username người được giao
	AssignAll  bool    `json:"assignAll"`  // giao cho mọi người
}

// AssigneeText: "" chưa giao, AssignAllText mọi người, hoặc username.
func (it Issue) AssigneeText() string {
	if it.AssignAll {
		return AssignAllText
	}
	return deref(it.Assignee)
}

const issueCols = `i.id, i.kind, i.target, i.detail, i.todo, i.resolved_at, i.resolved_by, i.assignee_id, u.username, i.assign_all`

func scanIssues(rows *sql.Rows) ([]Issue, error) {
	defer rows.Close()
	out := []Issue{}
	for rows.Next() {
		var it Issue
		if err := rows.Scan(&it.ID, &it.Kind, &it.Target, &it.Detail, &it.Todo, &it.ResolvedAt, &it.ResolvedBy, &it.AssigneeID, &it.Assignee, &it.AssignAll); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListIssues trả về mọi mục, chưa xử lý trước.
func ListIssues(ctx context.Context, q Querier) ([]Issue, error) {
	rows, err := q.QueryContext(ctx, `
SELECT `+issueCols+` FROM pending_issues i LEFT JOIN users u ON u.id = i.assignee_id
 ORDER BY i.resolved_at IS NOT NULL, i.kind, i.id`)
	if err != nil {
		return nil, err
	}
	return scanIssues(rows)
}

// ListMyIssues trả về mục chưa xử lý giao cho một người dùng hoặc cho mọi người (popup ở Tổng quan).
func ListMyIssues(ctx context.Context, q Querier, userID int64) ([]Issue, error) {
	rows, err := q.QueryContext(ctx, `
SELECT `+issueCols+` FROM pending_issues i LEFT JOIN users u ON u.id = i.assignee_id
 WHERE (i.assignee_id = ? OR i.assign_all = 1) AND i.resolved_at IS NULL
 ORDER BY i.kind, i.id`, userID)
	if err != nil {
		return nil, err
	}
	return scanIssues(rows)
}

// UserName là một người dùng để chọn người được giao (không có role, mật khẩu).
type UserName struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// ListUserNames trả về id + tên mọi người dùng, theo tên.
func ListUserNames(ctx context.Context, q Querier) ([]UserName, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, username FROM users ORDER BY username COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserName{}
	for rows.Next() {
		var u UserName
		if err := rows.Scan(&u.ID, &u.Username); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CountOpenIssues đếm mục chưa xử lý.
func CountOpenIssues(ctx context.Context, q Querier) (int, error) {
	return queryInt(ctx, q, `SELECT count(*) FROM pending_issues WHERE resolved_at IS NULL`)
}

// IssueCreate là dữ liệu thêm / sửa một mục cần xử lý.
type IssueCreate struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Detail string `json:"detail"`
	Todo   string `json:"todo"`
	// Giao cho: AssignAll = mọi người; không thì AssigneeID (nil = chưa giao).
	AssigneeID *int64 `json:"assigneeId"`
	AssignAll  bool   `json:"assignAll"`
}

// normalize cắt khoảng trắng và kiểm các ô bắt buộc / độ dài.
func (in *IssueCreate) normalize() error {
	in.Kind, in.Target = strings.TrimSpace(in.Kind), strings.TrimSpace(in.Target)
	in.Detail, in.Todo = strings.TrimSpace(in.Detail), strings.TrimSpace(in.Todo)
	switch {
	case in.Kind == "":
		return ruleErr("Nhập loại (ví dụ: Server, Subnet, Dây…)")
	case in.Target == "":
		return ruleErr("Nhập đối tượng (serial, CIDR, tên switch…)")
	case in.Detail == "":
		return ruleErr("Nhập nội dung cần xử lý")
	}
	for _, f := range []string{in.Kind, in.Target, in.Detail, in.Todo} {
		if len([]rune(f)) > 1000 {
			return ruleErr("Mỗi ô tối đa 1000 ký tự")
		}
	}
	if in.AssignAll {
		in.AssigneeID = nil
	}
	return nil
}

// AssignAllText là chữ hiện / ghi lịch sử khi mục giao cho mọi người.
const AssignAllText = "Mọi người"

// assigneeText trả về tên người được giao ("" = chưa giao, AssignAllText = mọi người); kiểm người dùng còn tồn tại.
func assigneeText(ctx context.Context, tx *sql.Tx, in IssueCreate) (string, error) {
	if in.AssignAll {
		return AssignAllText, nil
	}
	if in.AssigneeID == nil {
		return "", nil
	}
	var name string
	err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, *in.AssigneeID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ruleErr("Người được giao không còn tồn tại")
	}
	return name, err
}

func issueValues(in IssueCreate, assignee string) map[string]any {
	return map[string]any{"loại": in.Kind, "mục": in.Target, "nội dung": in.Detail, "cần làm": in.Todo, "giao cho": assignee}
}

func getIssue(ctx context.Context, q Querier, id int64) (Issue, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+issueCols+` FROM pending_issues i LEFT JOIN users u ON u.id = i.assignee_id WHERE i.id = ?`, id)
	if err != nil {
		return Issue{}, err
	}
	out, err := scanIssues(rows)
	if err != nil {
		return Issue{}, err
	}
	if len(out) == 0 {
		return Issue{}, ErrNotFound
	}
	return out[0], nil
}

// CreateIssue thêm tay một mục cần xử lý (Vận hành). Ghi lịch sử.
func CreateIssue(ctx context.Context, d *db.DB, actor audit.Actor, in IssueCreate) (Issue, error) {
	if err := in.normalize(); err != nil {
		return Issue{}, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback()
	id, err := createIssueTx(ctx, tx, actor, in, "Thêm mục cần chuẩn hóa")
	if err != nil {
		return Issue{}, err
	}
	if err := tx.Commit(); err != nil {
		return Issue{}, err
	}
	return getIssue(ctx, d.R, id)
}

// createIssueTx thêm một mục (đã normalize) trong transaction đang mở, ghi lịch sử với action cho trước.
func createIssueTx(ctx context.Context, tx *sql.Tx, actor audit.Actor, in IssueCreate, action string) (int64, error) {
	assignee, err := assigneeText(ctx, tx, in)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO pending_issues(kind, target, detail, todo, assignee_id, assign_all) VALUES (?, ?, ?, ?, ?, ?)`,
		in.Kind, in.Target, in.Detail, nullStr(in.Todo), in.AssigneeID, in.AssignAll)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "issue", ObjectID: &id, Action: action,
		New: issueValues(in, assignee)}); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateIssue sửa một mục: loại, đối tượng, nội dung, cần làm, người được giao (Vận hành). Ghi lịch sử cũ → mới.
func UpdateIssue(ctx context.Context, d *db.DB, actor audit.Actor, id int64, in IssueCreate) (Issue, error) {
	if err := in.normalize(); err != nil {
		return Issue{}, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback()
	cur, err := getIssue(ctx, tx, id)
	if err != nil {
		return Issue{}, err
	}
	assignee, err := assigneeText(ctx, tx, in)
	if err != nil {
		return Issue{}, err
	}
	oldIn := IssueCreate{Kind: cur.Kind, Target: cur.Target, Detail: cur.Detail, Todo: deref(cur.Todo)}
	oldV, newV := issueValues(oldIn, cur.AssigneeText()), issueValues(in, assignee)
	for k, v := range oldV {
		if newV[k] == v {
			delete(oldV, k)
			delete(newV, k)
		}
	}
	if len(newV) == 0 {
		return cur, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pending_issues SET kind = ?, target = ?, detail = ?, todo = ?, assignee_id = ?, assign_all = ? WHERE id = ?`,
		in.Kind, in.Target, in.Detail, nullStr(in.Todo), in.AssigneeID, in.AssignAll, id); err != nil {
		return Issue{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "issue", ObjectID: &id, Action: "Sửa mục cần chuẩn hóa",
		Old: oldV, New: newV}); err != nil {
		return Issue{}, err
	}
	if err := tx.Commit(); err != nil {
		return Issue{}, err
	}
	return getIssue(ctx, d.R, id)
}

// ResolveIssue đánh dấu đã xử lý / mở lại một mục (Vận hành). Ghi lịch sử.
func ResolveIssue(ctx context.Context, d *db.DB, actor audit.Actor, id int64, resolved bool) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := resolveIssueTx(ctx, tx, actor, id, resolved); err != nil {
		return err
	}
	return tx.Commit()
}

// resolveIssueTx: như ResolveIssue nhưng trong transaction đang mở. Đã đúng trạng thái thì không làm gì.
func resolveIssueTx(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, resolved bool) error {
	var target string
	var at sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT target, resolved_at FROM pending_issues WHERE id = ?`, id).Scan(&target, &at)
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
	return audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "issue", ObjectID: &id, Action: action, New: map[string]any{"mục": target}})
}
