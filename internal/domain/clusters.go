package domain

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// ClusterRow là một cụm switch kèm thông tin tổng hợp (tab Switch → Cụm switch).
type ClusterRow struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Note        *string  `json:"note"`
	SwitchCount int      `json:"switchCount"`
	Rooms       []string `json:"rooms"`   // DC/Hall đang có switch của cụm
	Subnets     int      `json:"subnets"` // subnet gắn với cụm
	Servers     int      `json:"servers"` // server đang cắm dây vào switch của cụm
	IPsUsed     int      `json:"ipsUsed"` // IP đã cấp trong các subnet của cụm
	// Vị trí khai báo (phân bậc Site → Building → DC/Hall): cấp thấp nhất được lưu, cấp trên suy ra. nil = chưa khai báo.
	SiteID     *int64  `json:"siteId"`
	Site       *string `json:"site"`
	BuildingID *int64  `json:"buildingId"`
	Building   *string `json:"building"`
	RoomID     *int64  `json:"roomId"`
	Room       *string `json:"room"`
}

// ListClusters trả về các cụm switch, xếp theo tên.
func ListClusters(ctx context.Context, q Querier) ([]ClusterRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT c.id, c.name, c.note,
       (SELECT count(*) FROM switches s WHERE s.cluster_id = c.id),
       (SELECT count(*) FROM ip_ranges r WHERE r.cluster_id = c.id),
       (SELECT count(DISTINCT cn.server_id) FROM connections cn
          JOIN switch_ports p ON p.id = cn.switch_port_id
          JOIN switch_members m ON m.id = p.member_id
          JOIN switches s ON s.id = m.switch_id WHERE s.cluster_id = c.id),
       (SELECT count(*) FROM ips i JOIN ip_ranges r ON r.id = i.range_id WHERE r.cluster_id = c.id),
       (SELECT group_concat(DISTINCT rm.code) FROM switches s
          JOIN switch_members m ON m.switch_id = s.id
          JOIN racks rk ON rk.id = m.rack_id
          JOIN rooms rm ON rm.id = rk.room_id WHERE s.cluster_id = c.id),
       cs.id, cs.name, cb.id, `+buildingLabelCB+`, crm.id, crm.code
  FROM switch_clusters c `+clusterLocationSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClusterRow{}
	for rows.Next() {
		var c ClusterRow
		var rooms sql.NullString
		if err := rows.Scan(&c.ID, &c.Name, &c.Note, &c.SwitchCount, &c.Subnets, &c.Servers, &c.IPsUsed, &rooms,
			&c.SiteID, &c.Site, &c.BuildingID, &c.Building, &c.RoomID, &c.Room); err != nil {
			return nil, err
		}
		c.Rooms = []string{}
		if rooms.Valid && rooms.String != "" {
			c.Rooms = strings.Split(rooms.String, ",")
			sort.Strings(c.Rooms)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(a, b int) bool { return naturalLess(out[a].Name, out[b].Name) })
	return out, nil
}

// ClusterSave: thêm / sửa cụm switch. Vị trí chọn theo phân bậc Site → Building → DC/Hall (không bắt buộc).
type ClusterSave struct {
	Name string `json:"name"`
	Note string `json:"note"`
	LocationPick
}

func (c *ClusterSave) normalize() error {
	name, err := cleanName(c.Name, "cụm")
	if err != nil {
		return err
	}
	if strings.ContainsAny(name, ",;") {
		return ruleErr("Tên cụm không được chứa dấu phẩy hoặc chấm phẩy")
	}
	for _, reserved := range []string{"Anycast", "Chưa gắn", "Dải mẹ", "Master Subnet"} {
		if strings.EqualFold(name, reserved) {
			return ruleErr("\"%s\" là loại subnet, không đặt làm tên cụm", name)
		}
	}
	c.Name = name
	c.Note = strings.TrimSpace(c.Note)
	if len([]rune(c.Note)) > 500 {
		return ruleErr("Ghi chú tối đa 500 ký tự")
	}
	return nil
}

func clusterNameTaken(ctx context.Context, tx *sql.Tx, name string, exceptID int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM switch_clusters WHERE lower(name) = lower(?) AND id <> ?`, name, exceptID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ruleErr("Đã có cụm %s", name)
	}
	return nil
}

func locText(label string) string {
	if label == "" {
		return "(chưa khai báo)"
	}
	return label
}

// CreateCluster thêm cụm switch (Quản trị).
func CreateCluster(ctx context.Context, d *db.DB, actor audit.Actor, req ClusterSave) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createCluster(ctx, tx, actor, req); return err })
	return id, err
}

func createCluster(ctx context.Context, tx *sql.Tx, actor audit.Actor, req ClusterSave) (int64, error) {
	if err := req.normalize(); err != nil {
		return 0, err
	}
	if err := clusterNameTaken(ctx, tx, req.Name, 0); err != nil {
		return 0, err
	}
	loc, err := resolveLocation(ctx, tx, req.LocationPick)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO switch_clusters(name, note, site_id, building_id, room_id) VALUES (?, ?, ?, ?, ?)`,
		req.Name, nullStr(req.Note), loc.site, loc.building, loc.room)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "cluster", ObjectID: &id, Action: "Thêm cụm switch",
		New: map[string]any{"tên": req.Name, "ghi chú": req.Note, "vị trí": locText(loc.label)}}); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateCluster đổi tên / ghi chú / vị trí cụm (Quản trị). Chặn khi switch của cụm nằm ngoài vị trí mới.
func UpdateCluster(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req ClusterSave) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateCluster(ctx, tx, actor, id, req) })
}

func updateCluster(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req ClusterSave) error {
	if err := req.normalize(); err != nil {
		return err
	}
	var oldName string
	var note sql.NullString
	var old LocationPick
	err := tx.QueryRowContext(ctx, `SELECT name, note, site_id, building_id, room_id FROM switch_clusters WHERE id = ?`, id).
		Scan(&oldName, &note, &old.SiteID, &old.BuildingID, &old.RoomID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	oldLoc, err := resolveLocation(ctx, tx, old)
	if err != nil {
		return err
	}
	loc, err := resolveLocation(ctx, tx, req.LocationPick)
	if err != nil {
		return err
	}
	if oldName == req.Name && note.String == req.Note && oldLoc.label == loc.label {
		return nil
	}
	if err := clusterNameTaken(ctx, tx, req.Name, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE switch_clusters SET name = ?, note = ?, site_id = ?, building_id = ?, room_id = ? WHERE id = ?`,
		req.Name, nullStr(req.Note), loc.site, loc.building, loc.room, id); err != nil {
		return err
	}
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "cluster", ObjectID: &id, Action: "Sửa cụm switch",
		Old: map[string]any{"tên": oldName, "ghi chú": note.String, "vị trí": locText(oldLoc.label)},
		New: map[string]any{"tên": req.Name, "ghi chú": req.Note, "vị trí": locText(loc.label)}}); err != nil {
		return err
	}
	return nil
}

// DeleteCluster xóa cụm không còn switch và subnet nào (Quản trị).
func DeleteCluster(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, `SELECT name FROM switch_clusters WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	sw, err := queryInt(ctx, tx, `SELECT count(*) FROM switches WHERE cluster_id = ?`, id)
	if err != nil {
		return err
	}
	rg, err := queryInt(ctx, tx, `SELECT count(*) FROM ip_ranges WHERE cluster_id = ?`, id)
	if err != nil {
		return err
	}
	if sw > 0 || rg > 0 {
		return ruleErr("Cụm %s còn %d switch và %d subnet: chuyển chúng sang cụm khác trước khi xóa", name, sw, rg)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM switch_clusters WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "cluster", ObjectID: &id, Action: "Xóa cụm switch",
		Old: map[string]any{"tên": name}}); err != nil {
		return err
	}
	return tx.Commit()
}
