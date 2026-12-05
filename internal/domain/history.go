package domain

import (
	"context"
	"strings"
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
	ObjectType string
	Actor      string
	Query      string // tìm trong hành động, giá trị cũ/mới, nhãn đối tượng
	From, To   string // 'YYYY-MM-DD HH:MM:SS' UTC, tính cả hai đầu
	BeforeID   int64  // phân trang: lấy các dòng có id < BeforeID
	Limit      int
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
  WHEN 'vlan'         THEN (SELECT 'vlan-' || vlan_no FROM vlans WHERE id = h.object_id)
  WHEN 'server_model' THEN (SELECT name FROM server_models WHERE id = h.object_id)
  WHEN 'switch_model' THEN (SELECT name FROM switch_models WHERE id = h.object_id)
  WHEN 'user'         THEN (SELECT username FROM users WHERE id = h.object_id)
  WHEN 'issue'        THEN (SELECT target FROM pending_issues WHERE id = h.object_id)
END`

// ListHistory trả về lịch sử mới nhất trước, theo bộ lọc.
func ListHistory(ctx context.Context, q Querier, f HistoryFilter) (HistoryPage, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	var where []string
	var args []any
	if f.ObjectType != "" {
		where = append(where, "h.object_type = ?")
		args = append(args, f.ObjectType)
	}
	if f.Actor != "" {
		where = append(where, "h.actor = ?")
		args = append(args, f.Actor)
	}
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
	sqlText := `SELECT h.id, h.at, h.actor, h.action, h.old_value, h.new_value, h.object_type, h.object_id,
       coalesce(` + historyLabelSQL + `, '')
  FROM history h`
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY h.id DESC LIMIT ?"
	args = append(args, f.Limit+1)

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
