package domain

import (
	"cmp"
	"context"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// ObjectTypeLabels: tên hiển thị của object_type trong bảng history.
var ObjectTypeLabels = map[string]string{
	"server":       "Server",
	"switch":       "Switch",
	"range":        "Subnet",
	"rack":         "Rack",
	"cluster":      "Cụm switch",
	"vlan":         "VLAN",
	"site":         "Site",
	"building":     "Building",
	"room":         "DC/Hall",
	"zone":         "Zone",
	"server_model": "Model server",
	"switch_model": "Model switch",
	"user":         "Người dùng",
	"backup":       "Backup",
	"import":       "Import Excel",
	"issue":        "Cần chuẩn hóa",
	"settings":     "Cài đặt",
	"history":      "Lịch sử",
}

// HistoryEntry là một dòng trong màn lịch sử toàn hệ thống.
type HistoryEntry struct {
	HistoryRow
	ObjectType  string `json:"objectType"`
	ObjectID    *int64 `json:"objectId"`
	ObjectLabel string `json:"objectLabel"` // serial, tên switch, CIDR...; "" khi đối tượng đã bị xóa
}

// HistoryFilter lọc lịch sử. Trường rỗng = không lọc.
type HistoryFilter struct {
	ObjectTypes []string // khớp một trong các loại
	Actors      []string // khớp một trong các người làm
	Query       string   // tìm trong hành động, giá trị cũ/mới, nhãn đối tượng
	From, To    string   // 'YYYY-MM-DD HH:MM:SS' UTC, tính cả hai đầu
	BeforeID    int64    // phân trang: lấy các dòng có id < BeforeID
	Limit       int
}

// HistoryPage là một trang kết quả; NextBeforeID = 0 khi hết.
type HistoryPage struct {
	Items        []HistoryEntry `json:"items"`
	NextBeforeID int64          `json:"nextBeforeId"`
	Actors       []string       `json:"actors"` // mọi người đã từng thao tác, để lọc
}

const historyLabelSQL = `
CASE h.object_type
  WHEN 'server'       THEN (SELECT serial FROM servers WHERE id = h.object_id)
  WHEN 'switch'       THEN (SELECT name FROM switches WHERE id = h.object_id)
  WHEN 'range'        THEN (SELECT cidr FROM ip_ranges WHERE id = h.object_id)
  WHEN 'site'         THEN (SELECT name FROM sites WHERE id = h.object_id)
  WHEN 'building'     THEN (SELECT name FROM buildings WHERE id = h.object_id)
  WHEN 'room'         THEN (SELECT code FROM rooms WHERE id = h.object_id)
  WHEN 'rack'         THEN (SELECT ro.code || '.' || ra.code FROM racks ra JOIN rooms ro ON ro.id = ra.room_id WHERE ra.id = h.object_id)
  WHEN 'zone'         THEN (SELECT name FROM zones WHERE id = h.object_id)
  WHEN 'cluster'      THEN (SELECT name FROM switch_clusters WHERE id = h.object_id)
  WHEN 'vlan'         THEN (SELECT vlan_no || '(' || name || ')' FROM vlans WHERE id = h.object_id)
  WHEN 'server_model' THEN (SELECT name FROM server_models WHERE id = h.object_id)
  WHEN 'switch_model' THEN (SELECT name FROM switch_models WHERE id = h.object_id)
  WHEN 'user'         THEN coalesce((SELECT username FROM users WHERE id = h.object_id),
                            CASE WHEN json_valid(h.old_value) THEN json_extract(h.old_value, '$.username') END,
                            CASE WHEN json_valid(h.new_value) THEN json_extract(h.new_value, '$.username') END)
  WHEN 'issue'        THEN (SELECT target FROM pending_issues WHERE id = h.object_id)
END`

// ListHistory trả về lịch sử mới nhất trước, theo bộ lọc.
func ListHistory(ctx context.Context, q Querier, f HistoryFilter) (HistoryPage, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where, args := historyWhere(f)
	sqlText := `SELECT h.id, h.at, h.actor, h.action, h.old_value, h.new_value, h.object_type, h.object_id,
       coalesce(` + historyLabelSQL + `, '')
  FROM history h`
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY h.id DESC LIMIT ?"
	args = append(args, f.Limit+1)
	return listHistory(ctx, q, f, sqlText, args)
}

// inList thêm điều kiện "col IN (...)" khi có giá trị (rỗng = không lọc).
func inList(where []string, args []any, col string, vals []string) ([]string, []any) {
	if len(vals) == 0 {
		return where, args
	}
	marks := make([]string, len(vals))
	for i, v := range vals {
		marks[i] = "?"
		args = append(args, v)
	}
	return append(where, col+" IN ("+strings.Join(marks, ",")+")"), args
}

// historyWhere dựng điều kiện lọc (bảng history bí danh h) từ bộ lọc.
func historyWhere(f HistoryFilter) ([]string, []any) {
	var where []string
	var args []any
	where, args = inList(where, args, "h.object_type", f.ObjectTypes)
	where, args = inList(where, args, "h.actor", f.Actors)
	if f.From != "" {
		where = append(where, "h.at >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "h.at <= ?")
		args = append(args, f.To)
	}
	if f.BeforeID > 0 {
		where = append(where, "h.id < ?")
		args = append(args, f.BeforeID)
	}
	for _, w := range strings.Fields(f.Query) {
		where = append(where, `(instr(lower(h.action), ?) > 0 OR instr(lower(coalesce(h.old_value, '')), ?) > 0
		  OR instr(lower(coalesce(h.new_value, '')), ?) > 0 OR instr(lower(coalesce(`+historyLabelSQL+`, '')), ?) > 0)`)
		lw := strings.ToLower(w)
		args = append(args, lw, lw, lw, lw)
	}
	return where, args
}

func listHistory(ctx context.Context, q Querier, f HistoryFilter, sqlText string, args []any) (HistoryPage, error) {
	rows, err := q.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return HistoryPage{}, err
	}
	defer rows.Close()
	page := HistoryPage{Items: []HistoryEntry{}, Actors: []string{}}
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Action, &e.Old, &e.New, &e.ObjectType, &e.ObjectID, &e.ObjectLabel); err != nil {
			return HistoryPage{}, err
		}
		page.Items = append(page.Items, e)
	}
	if err := rows.Err(); err != nil {
		return HistoryPage{}, err
	}
	rows.Close()
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		page.NextBeforeID = page.Items[f.Limit-1].ID
	}

	ar, err := q.QueryContext(ctx, `SELECT DISTINCT actor FROM history ORDER BY lower(actor)`)
	if err != nil {
		return HistoryPage{}, err
	}
	defer ar.Close()
	for ar.Next() {
		var a string
		if err := ar.Scan(&a); err != nil {
			return HistoryPage{}, err
		}
		page.Actors = append(page.Actors, a)
	}
	return page, ar.Err()
}

// HistoryDelete chọn các dòng lịch sử cần xóa: IDs (tick từng dòng) hoặc All = mọi dòng khớp Filter
// (bộ lọc rỗng = toàn bộ lịch sử).
type HistoryDelete struct {
	IDs    []int64
	All    bool
	Filter HistoryFilter
}

// MaxHistoryDeleteIDs giới hạn số dòng tick trong một lần xóa.
const MaxHistoryDeleteIDs = 5000

// DeleteHistory xóa lịch sử (chỉ Quản trị, kiểm ở API). Sau khi xóa ghi một dòng "Xóa lịch sử"
// (ai, lúc nào, bao nhiêu dòng, theo bộ lọc nào) trong cùng transaction, nên lịch sử không bao giờ trống hẳn.
func DeleteHistory(ctx context.Context, d *db.DB, actor audit.Actor, req HistoryDelete) (int64, error) {
	var where []string
	var args []any
	detail := map[string]any{}
	switch {
	case req.All:
		f := req.Filter
		f.BeforeID, f.Limit = 0, 0
		where, args = historyWhere(f)
		if len(where) == 0 {
			detail["phạm vi"] = "toàn bộ lịch sử"
		} else {
			detail["phạm vi"] = "theo bộ lọc"
			types := make([]string, len(f.ObjectTypes))
			for i, t := range f.ObjectTypes {
				types[i] = cmp.Or(ObjectTypeLabels[t], t)
			}
			for k, v := range map[string]string{"đối tượng": strings.Join(types, ", "), "người làm": strings.Join(f.Actors, ", "),
				"từ": f.From, "đến": f.To, "tìm": f.Query} {
				if v != "" {
					detail[k] = v
				}
			}
		}
	case len(req.IDs) == 0:
		return 0, ruleErr("Chưa chọn dòng lịch sử nào")
	case len(req.IDs) > MaxHistoryDeleteIDs:
		return 0, ruleErr("Mỗi lần xóa tối đa %d dòng đã chọn; dùng \"Xóa tất cả\" theo bộ lọc nếu cần xóa nhiều hơn", MaxHistoryDeleteIDs)
	default:
		marks := make([]string, len(req.IDs))
		for i, id := range req.IDs {
			marks[i] = "?"
			args = append(args, id)
		}
		where = []string{"h.id IN (" + strings.Join(marks, ",") + ")"}
		detail["phạm vi"] = "các dòng đã chọn"
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	sqlText := `DELETE FROM history WHERE id IN (SELECT h.id FROM history h`
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += ")"
	res, err := tx.ExecContext(ctx, sqlText, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ruleErr("Không có dòng lịch sử nào để xóa (có thể đã bị xóa, hãy tải lại trang)")
	}
	detail["số dòng"] = n
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "history", Action: "Xóa lịch sử", New: detail}); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
