package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Danh mục VLAN (migration 0007, quyết định 2026-12-03):
//   - Số VLAN 1–4094 duy nhất toàn hệ thống.
//   - VLAN hoặc Public (không zone), hoặc thuộc đúng một zone.
//   - Subnet thuộc VLAN thì zone của subnet = zone của VLAN (ip_ranges.zone_id luôn đồng bộ).
//
// Tên hiển thị: Public → "vlan-200(public)"; thuộc zone → "<tên zone> (vlan-104)".

// vlanJoinSQL nối VLAN (v) và zone của VLAN (vz) vào truy vấn có ip_ranges r.
const vlanJoinSQL = `
  LEFT JOIN vlans v ON v.id = r.vlan_id
  LEFT JOIN zones vz ON vz.id = v.zone_id`

// vlanLabelSQL là tên hiển thị VLAN của subnet r (cần vlanJoinSQL).
const vlanLabelSQL = `CASE WHEN v.id IS NULL THEN NULL
       WHEN v.is_public = 1 THEN 'vlan-' || v.vlan_no || '(public)'
       ELSE coalesce(vz.name, '?') || ' (vlan-' || v.vlan_no || ')' END`

// VLANName là tên hiển thị VLAN (cùng quy ước với vlanLabelSQL).
func VLANName(no int, public bool, zone string) string {
	if public {
		return fmt.Sprintf("vlan-%d(public)", no)
	}
	return fmt.Sprintf("%s (vlan-%d)", zone, no)
}

// ParseVLANNo đọc số VLAN từ chữ: "200", "vlan-200", "VLAN 200", "vlan-200(public)", "DMZ-Zone-4 (vlan-104)".
func ParseVLANNo(s string) (int, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndex(t, "vlan"); i >= 0 {
		t = t[i+len("vlan"):]
	}
	t = strings.TrimSuffix(t, ")")
	t = strings.TrimSuffix(t, "(public")
	t = strings.Trim(t, " -_")
	n, err := strconv.Atoi(t)
	if err != nil || n < 1 || n > 4094 {
		return 0, false
	}
	return n, true
}

// VLANRow là một VLAN trong tab VLAN.
type VLANRow struct {
	ID      int64   `json:"id"`
	No      int     `json:"no"`
	Public  bool    `json:"public"`
	ZoneID  *int64  `json:"zoneId"`
	Zone    *string `json:"zone"`
	ZoneDMZ bool    `json:"zoneDmz"`
	Name    string  `json:"name"`
	Note    *string `json:"note"`
	Subnets int     `json:"subnets"` // số subnet thuộc VLAN
	Usable  int     `json:"usable"`  // IP cấp được trên subnet đang cấp IP
	Used    int     `json:"used"`    // IP đã cấp
}

// ListVLANs trả về mọi VLAN, xếp theo số, kèm số subnet và IP.
func ListVLANs(ctx context.Context, q Querier) ([]VLANRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT v.id, v.vlan_no, v.is_public, v.zone_id, z.name, coalesce(z.is_dmz, 0), v.note
  FROM vlans v LEFT JOIN zones z ON z.id = v.zone_id ORDER BY v.vlan_no`)
	if err != nil {
		return nil, err
	}
	out := []VLANRow{}
	idx := map[int64]int{}
	for rows.Next() {
		var v VLANRow
		if err := rows.Scan(&v.ID, &v.No, &v.Public, &v.ZoneID, &v.Zone, &v.ZoneDMZ, &v.Note); err != nil {
			rows.Close()
			return nil, err
		}
		v.Name = VLANName(v.No, v.Public, deref(v.Zone))
		idx[v.ID] = len(out)
		out = append(out, v)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	ranges, err := ListRanges(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, r := range ranges {
		if r.VLANID == nil {
			continue
		}
		i, ok := idx[*r.VLANID]
		if !ok {
			continue
		}
		out[i].Subnets++
		if r.Assignable {
			out[i].Usable += r.Usable
		}
		out[i].Used += r.Used
	}
	return out, nil
}

// VLANSave là dữ liệu thêm / sửa VLAN: Public, hoặc ZoneID.
type VLANSave struct {
	No     int    `json:"no"`
	Public bool   `json:"public"`
	ZoneID *int64 `json:"zoneId"`
	Note   string `json:"note"`
}

func (v *VLANSave) normalize() error {
	v.Note = strings.TrimSpace(v.Note)
	if v.No < 1 || v.No > 4094 {
		return ruleErr("Số VLAN phải từ 1 đến 4094")
	}
	if v.Public {
		v.ZoneID = nil
	} else if v.ZoneID == nil {
		return ruleErr("VLAN phải là Public hoặc thuộc một zone: chọn zone hoặc tick Public")
	}
	if len([]rune(v.Note)) > 500 {
		return ruleErr("Ghi chú tối đa 500 ký tự")
	}
	return nil
}

// vlanAudit trả về giá trị ghi lịch sử và tên zone (rỗng nếu Public).
func vlanAudit(ctx context.Context, tx *sql.Tx, v VLANSave) (map[string]any, string, error) {
	zone := ""
	if v.ZoneID != nil {
		err := tx.QueryRowContext(ctx, `SELECT name FROM zones WHERE id = ?`, *v.ZoneID).Scan(&zone)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ruleErr("Zone không tồn tại, hãy tải lại trang")
		}
		if err != nil {
			return nil, "", err
		}
	}
	return map[string]any{"vlan": VLANName(v.No, v.Public, zone), "ghi chú": v.Note}, zone, nil
}

func vlanNoTaken(ctx context.Context, tx *sql.Tx, no int, exceptID int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM vlans WHERE vlan_no = ? AND id <> ?`, no, exceptID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ruleErr("Đã có VLAN %d", no)
	}
	return nil
}

// CreateVLAN thêm VLAN (Vận hành).
func CreateVLAN(ctx context.Context, d *db.DB, actor audit.Actor, req VLANSave) (int64, error) {
	if err := req.normalize(); err != nil {
		return 0, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := vlanNoTaken(ctx, tx, req.No, 0); err != nil {
		return 0, err
	}
	newV, _, err := vlanAudit(ctx, tx, req)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO vlans(vlan_no, is_public, zone_id, note) VALUES (?, ?, ?, ?)`,
		req.No, req.Public, req.ZoneID, nullStr(req.Note))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "vlan", ObjectID: &id, Action: "Thêm VLAN", New: newV}); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// UpdateVLAN sửa số / Public-zone / ghi chú VLAN (Vận hành). Đổi zone → mọi subnet của VLAN đổi zone theo.
func UpdateVLAN(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req VLANSave) error {
	if err := req.normalize(); err != nil {
		return err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old VLANSave
	var note sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT vlan_no, is_public, zone_id, note FROM vlans WHERE id = ?`, id).
		Scan(&old.No, &old.Public, &old.ZoneID, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	old.Note = note.String
	sameZone := (old.ZoneID == nil) == (req.ZoneID == nil) && (old.ZoneID == nil || *old.ZoneID == *req.ZoneID)
	if old.No == req.No && old.Public == req.Public && sameZone && old.Note == req.Note {
		return nil
	}
	if err := vlanNoTaken(ctx, tx, req.No, id); err != nil {
		return err
	}
	oldV, _, err := vlanAudit(ctx, tx, old)
	if err != nil {
		return err
	}
	newV, _, err := vlanAudit(ctx, tx, req)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vlans SET vlan_no = ?, is_public = ?, zone_id = ?, note = ? WHERE id = ?`,
		req.No, req.Public, req.ZoneID, nullStr(req.Note), id); err != nil {
		return err
	}
	if !sameZone {
		res, err := tx.ExecContext(ctx, `UPDATE ip_ranges SET zone_id = ? WHERE vlan_id = ?`, req.ZoneID, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		newV["subnet đổi zone"] = n
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "vlan", ObjectID: &id, Action: "Sửa VLAN", Old: oldV, New: newV}); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteVLAN xóa VLAN không còn subnet nào (Vận hành).
func DeleteVLAN(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v VLANSave
	err = tx.QueryRowContext(ctx, `SELECT vlan_no, is_public, zone_id FROM vlans WHERE id = ?`, id).Scan(&v.No, &v.Public, &v.ZoneID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ip_ranges WHERE vlan_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ruleErr("VLAN %d còn %d subnet: chuyển các subnet sang VLAN khác rồi mới xóa", v.No, n)
	}
	oldV, _, err := vlanAudit(ctx, tx, v)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM vlans WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "vlan", ObjectID: &id, Action: "Xóa VLAN", Old: oldV}); err != nil {
		return err
	}
	return tx.Commit()
}
