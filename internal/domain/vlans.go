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
//   - VLAN là Public, Local hoặc thường (quyết định 2026-12-04 thêm Local). VLAN thường bắt buộc thuộc một zone;
//     Public / Local được chọn zone (không bắt buộc), Public không được thuộc zone DMZ (quyết định 2026-12-10).
//   - Subnet thuộc VLAN thì zone của subnet = zone của VLAN (ip_ranges.zone_id luôn đồng bộ).
//
// Tên VLAN (cột name, migration 0022, 2026-12-29) do người dùng đặt, bắt buộc.
// Tên hiển thị: "<số>(<tên>) | <nhãn>", ví dụ "204(App-Web) | Public" (trước 2026-12-29: "vlan-204 | <nhãn>"). Nhãn tự suy ra: Public (VLAN Public), DMZ (thuộc zone DMZ);
// còn lại là nhãn tự đặt của VLAN (trống → chỉ "204(App-Web)"). Subnet Anycast không có VLAN, giao diện ghi "Anycast".

// vlanJoinSQL nối VLAN (v) và zone của VLAN (vz) vào truy vấn có ip_ranges r.
const vlanJoinSQL = `
  LEFT JOIN vlans v ON v.id = r.vlan_id
  LEFT JOIN zones vz ON vz.id = v.zone_id`

// vlanTagSQL là nhãn của VLAN v (zone vz), NULL khi không có.
const vlanTagSQL = `CASE WHEN v.is_public = 1 THEN 'Public' WHEN v.is_local = 1 THEN 'Local' WHEN coalesce(vz.is_dmz, 0) = 1 THEN 'DMZ'
       ELSE nullif(trim(coalesce(v.label, '')), '') END`

// vlanLabelSQL là tên hiển thị VLAN của subnet r (cần vlanJoinSQL).
const vlanLabelSQL = `CASE WHEN v.id IS NULL THEN NULL
       ELSE v.vlan_no || '(' || v.name || ')' || coalesce(' | ' || ` + vlanTagSQL + `, '') END`

// Nhãn VLAN tự suy ra (không đặt làm nhãn tự đặt được).
const (
	VLANTagPublic  = "Public"
	VLANTagLocal   = "Local"
	VLANTagDMZ     = "DMZ"
	VLANTagAnycast = "Anycast"
)

// VLANTag là nhãn VLAN: Public, Local, DMZ (thuộc zone DMZ), hoặc nhãn tự đặt (có thể "").
func VLANTag(public, local, zoneDMZ bool, label string) string {
	switch {
	case public:
		return VLANTagPublic
	case local:
		return VLANTagLocal
	case zoneDMZ:
		return VLANTagDMZ
	}
	return strings.TrimSpace(label)
}

// VLANText là số + tên VLAN: "204(App-Web)".
func VLANText(no int, title string) string {
	return fmt.Sprintf("%d(%s)", no, title)
}

// VLANName là tên hiển thị VLAN (cùng quy ước với vlanLabelSQL): "204(App-Web) | Public", "204(App-Web)" khi không nhãn.
func VLANName(no int, title, tag string) string {
	if tag == "" {
		return VLANText(no, title)
	}
	return fmt.Sprintf("%s | %s", VLANText(no, title), tag)
}

// ParseVLANNo đọc số VLAN từ chữ: "200", "204(App-Web)", "204(App-Web) | Public", "vlan-200", "VLAN 200",
// "vlan-204 | Public", và tên cũ "vlan-200(public)", "DMZ-Zone-4 (vlan-104)".
func ParseVLANNo(s string) (int, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(t, "("); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(t[:i])); err == nil { // "204(tên)": tên có thể chứa chữ "vlan"
			if n < 1 || n > 4094 {
				return 0, false
			}
			return n, true
		}
	}
	if i := strings.Index(t, "|"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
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
	Local   bool    `json:"local"`
	ZoneID  *int64  `json:"zoneId"`
	Zone    *string `json:"zone"`
	ZoneDMZ bool    `json:"zoneDmz"`
	Title   string  `json:"title"` // tên VLAN người dùng đặt
	Label   *string `json:"label"` // nhãn tự đặt (chỉ dùng khi không Public, zone không DMZ)
	Tag     string  `json:"tag"`   // nhãn hiển thị: Public | DMZ | nhãn tự đặt | ""
	Name    string  `json:"name"` // tên hiển thị "204(App-Web) | Public"
	Note    *string `json:"note"`
	Subnets int     `json:"subnets"` // số subnet thuộc VLAN
	Usable  int     `json:"usable"`  // IP cấp được trên subnet đang cấp IP
	Used    int     `json:"used"`    // IP đã cấp
}

// ListVLANs trả về mọi VLAN, xếp theo số, kèm số subnet và IP.
func ListVLANs(ctx context.Context, q Querier) ([]VLANRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT v.id, v.vlan_no, v.name, v.is_public, v.is_local, v.zone_id, z.name, coalesce(z.is_dmz, 0), v.label, v.note
  FROM vlans v LEFT JOIN zones z ON z.id = v.zone_id ORDER BY v.vlan_no`)
	if err != nil {
		return nil, err
	}
	out := []VLANRow{}
	idx := map[int64]int{}
	for rows.Next() {
		var v VLANRow
		if err := rows.Scan(&v.ID, &v.No, &v.Title, &v.Public, &v.Local, &v.ZoneID, &v.Zone, &v.ZoneDMZ, &v.Label, &v.Note); err != nil {
			rows.Close()
			return nil, err
		}
		v.Tag = VLANTag(v.Public, v.Local, v.ZoneDMZ, deref(v.Label))
		v.Name = VLANName(v.No, v.Title, v.Tag)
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

// VLANSave là dữ liệu thêm / sửa VLAN: Public / Local (zone tùy chọn), hoặc ZoneID bắt buộc.
type VLANSave struct {
	No     int    `json:"no"`
	Title  string `json:"title"` // tên VLAN, bắt buộc
	Public bool   `json:"public"`
	Local  bool   `json:"local"` // mạng nội bộ: như Public, không thuộc zone
	ZoneID *int64 `json:"zoneId"`
	Label  string `json:"label"` // nhãn tự đặt: bỏ qua khi Public hoặc zone DMZ (nhãn tự suy ra)
	Note   string `json:"note"`
}

func (v *VLANSave) normalize() error {
	v.Note = strings.TrimSpace(v.Note)
	v.Label = strings.Join(strings.Fields(v.Label), " ")
	v.Title = strings.Join(strings.Fields(v.Title), " ")
	if v.Title == "" {
		return ruleErr("Nhập tên VLAN")
	}
	if len([]rune(v.Title)) > 60 {
		return ruleErr("Tên VLAN tối đa 60 ký tự")
	}
	if strings.Contains(v.Title, "|") {
		return ruleErr("Tên VLAN không được chứa dấu |")
	}
	if v.Public && v.Local {
		return ruleErr("VLAN chỉ là Public hoặc Local, không cả hai")
	}
	if v.Public || v.Local {
		v.Label = ""
	}
	if len([]rune(v.Label)) > 50 {
		return ruleErr("Nhãn VLAN tối đa 50 ký tự")
	}
	for _, t := range []string{VLANTagPublic, VLANTagLocal, VLANTagDMZ, VLANTagAnycast} {
		if strings.EqualFold(v.Label, t) {
			return ruleErr("Nhãn \"%s\" là nhãn tự suy ra (VLAN Public / Local / zone DMZ / subnet Anycast), không đặt tay được", t)
		}
	}
	if v.No < 1 || v.No > 4094 {
		return ruleErr("Số VLAN phải từ 1 đến 4094")
	}
	if !v.Public && !v.Local && v.ZoneID == nil {
		return ruleErr("VLAN phải là Public, Local hoặc thuộc một zone: chọn loại hoặc chọn zone")
	}
	if len([]rune(v.Note)) > 500 {
		return ruleErr("Ghi chú tối đa 500 ký tự")
	}
	return nil
}

// vlanAudit trả về giá trị ghi lịch sử và tên zone (rỗng nếu không thuộc zone).
// Public + zone DMZ: CHẶN. Zone DMZ → nhãn tự suy ra "DMZ", bỏ nhãn tự đặt (v.Label = "").
func vlanAudit(ctx context.Context, tx *sql.Tx, v *VLANSave) (map[string]any, string, error) {
	zone, dmz := "", false
	if v.ZoneID != nil {
		err := tx.QueryRowContext(ctx, `SELECT name, is_dmz FROM zones WHERE id = ?`, *v.ZoneID).Scan(&zone, &dmz)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ruleErr("Zone không tồn tại, hãy tải lại trang")
		}
		if err != nil {
			return nil, "", err
		}
	}
	if dmz && v.Public {
		return nil, "", ruleErr("VLAN Public không được thuộc zone DMZ (%s): chọn zone khác hoặc bỏ zone", zone)
	}
	if dmz {
		v.Label = ""
	}
	m := map[string]any{"vlan": VLANName(v.No, v.Title, VLANTag(v.Public, v.Local, dmz, v.Label)), "ghi chú": v.Note}
	if zone != "" {
		m["zone"] = zone
	}
	return m, zone, nil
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
func CreateVLAN(ctx context.Context, d *db.DB, actor audit.Actor, req VLANSave) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createVLAN(ctx, tx, actor, req); return err })
	return id, err
}

func createVLAN(ctx context.Context, tx *sql.Tx, actor audit.Actor, req VLANSave) (int64, error) {
	if err := req.normalize(); err != nil {
		return 0, err
	}
	if err := vlanNoTaken(ctx, tx, req.No, 0); err != nil {
		return 0, err
	}
	newV, _, err := vlanAudit(ctx, tx, &req)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO vlans(vlan_no, name, is_public, is_local, zone_id, label, note) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		req.No, req.Title, req.Public, req.Local, req.ZoneID, nullStr(req.Label), nullStr(req.Note))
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
	return id, nil
}

// UpdateVLAN sửa số / Public-zone / ghi chú VLAN (Vận hành). Đổi zone → mọi subnet của VLAN đổi zone theo.
func UpdateVLAN(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req VLANSave) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateVLAN(ctx, tx, actor, id, req) })
}

func updateVLAN(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req VLANSave) error {
	if err := req.normalize(); err != nil {
		return err
	}
	var old VLANSave
	var note, label sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT vlan_no, name, is_public, is_local, zone_id, label, note FROM vlans WHERE id = ?`, id).
		Scan(&old.No, &old.Title, &old.Public, &old.Local, &old.ZoneID, &label, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	old.Note, old.Label = note.String, label.String
	sameZone := (old.ZoneID == nil) == (req.ZoneID == nil) && (old.ZoneID == nil || *old.ZoneID == *req.ZoneID)
	if err := vlanNoTaken(ctx, tx, req.No, id); err != nil {
		return err
	}
	oldV, _, err := vlanAudit(ctx, tx, &old)
	if err != nil {
		return err
	}
	newV, _, err := vlanAudit(ctx, tx, &req)
	if err != nil {
		return err
	}
	if old.No == req.No && old.Title == req.Title && old.Public == req.Public && old.Local == req.Local && sameZone && old.Note == req.Note && old.Label == req.Label {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vlans SET vlan_no = ?, name = ?, is_public = ?, is_local = ?, zone_id = ?, label = ?, note = ? WHERE id = ?`,
		req.No, req.Title, req.Public, req.Local, req.ZoneID, nullStr(req.Label), nullStr(req.Note), id); err != nil {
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
	return nil
}

// DeleteVLAN xóa VLAN không còn subnet nào (Vận hành).
func DeleteVLAN(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v VLANSave
	err = tx.QueryRowContext(ctx, `SELECT vlan_no, name, is_public, is_local, zone_id FROM vlans WHERE id = ?`, id).Scan(&v.No, &v.Title, &v.Public, &v.Local, &v.ZoneID)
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
	oldV, _, err := vlanAudit(ctx, tx, &v)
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
