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

// ZoneRow là một zone trong màn Zone / VLAN.
type ZoneRow struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	DMZ    bool     `json:"dmz"`
	Note   *string  `json:"note"`
	Ranges int      `json:"ranges"` // số range thuộc zone
	VLANs  []string `json:"vlans"`  // các VLAN ("204(tên)") của subnet trong zone, xếp tự nhiên
	Usable int      `json:"usable"` // IP cấp được trên range đang cấp IP
	Used   int      `json:"used"`   // IP đã cấp
}

// ListZones trả về mọi zone kèm số range, VLAN và IP.
func ListZones(ctx context.Context, q Querier) ([]ZoneRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, is_dmz, note FROM zones ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []ZoneRow{}
	idx := map[int64]int{}
	for rows.Next() {
		var z ZoneRow
		if err := rows.Scan(&z.ID, &z.Name, &z.DMZ, &z.Note); err != nil {
			rows.Close()
			return nil, err
		}
		z.VLANs = []string{}
		idx[z.ID] = len(out)
		out = append(out, z)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	ranges, err := ListRanges(ctx, q)
	if err != nil {
		return nil, err
	}
	zoneOf := map[string]int64{}
	for _, z := range out {
		zoneOf[z.Name] = z.ID
	}
	seen := map[int64]map[string]bool{}
	for _, r := range ranges {
		if r.Zone == nil {
			continue
		}
		i, ok := idx[zoneOf[*r.Zone]]
		if !ok {
			continue
		}
		z := &out[i]
		z.Ranges++
		if r.Assignable {
			z.Usable += r.Usable
		}
		z.Used += r.Used
		if r.VLANNo != nil && r.VLAN != nil {
			name, _, _ := strings.Cut(*r.VLAN, " | ") // "204(App-Web)", bỏ nhãn
			if seen[z.ID] == nil {
				seen[z.ID] = map[string]bool{}
			}
			if !seen[z.ID][name] {
				seen[z.ID][name] = true
				z.VLANs = append(z.VLANs, name)
			}
		}
	}
	for i := range out {
		sort.Slice(out[i].VLANs, func(a, b int) bool { return naturalLess(out[i].VLANs[a], out[i].VLANs[b]) })
	}
	return out, nil
}

// naturalLess: "VLAN 9" < "VLAN 10".
func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if isDigit(ca) && isDigit(cb) {
			ja, jb := ia, ib
			for ja < len(a) && isDigit(a[ja]) {
				ja++
			}
			for jb < len(b) && isDigit(b[jb]) {
				jb++
			}
			na, nb := strings.TrimLeft(a[ia:ja], "0"), strings.TrimLeft(b[ib:jb], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			ia, ib = ja, jb
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a)-ia < len(b)-ib
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ZoneSave là dữ liệu thêm / sửa zone.
type ZoneSave struct {
	Name string `json:"name"`
	DMZ  bool   `json:"dmz"`
	Note string `json:"note"`
}

func (z *ZoneSave) normalize() error {
	z.Name = strings.Join(strings.Fields(z.Name), " ")
	z.Note = strings.TrimSpace(z.Note)
	if z.Name == "" {
		return ruleErr("Nhập tên zone")
	}
	if len([]rune(z.Name)) > 100 {
		return ruleErr("Tên zone tối đa 100 ký tự")
	}
	if IsReservedZoneName(z.Name) {
		return ruleErr("Không đặt zone tên \"%s\": Public là thuộc tính của VLAN, không phải zone", z.Name)
	}
	return nil
}

func (z ZoneSave) audit() map[string]any {
	return map[string]any{"tên": z.Name, "DMZ": z.DMZ, "ghi chú": z.Note}
}

func zoneNameTaken(ctx context.Context, tx *sql.Tx, name string, exceptID int64) error {
	var other string
	err := tx.QueryRowContext(ctx, `SELECT name FROM zones WHERE lower(name) = lower(?) AND id <> ?`, name, exceptID).Scan(&other)
	if err == nil {
		return ruleErr("Đã có zone %s", other)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// CreateZone thêm zone (Vận hành). Giao diện mặc định tick DMZ (zone sau firewall).
func CreateZone(ctx context.Context, d *db.DB, actor audit.Actor, req ZoneSave) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createZone(ctx, tx, actor, req); return err })
	return id, err
}

func createZone(ctx context.Context, tx *sql.Tx, actor audit.Actor, req ZoneSave) (int64, error) {
	if err := req.normalize(); err != nil {
		return 0, err
	}
	if err := zoneNameTaken(ctx, tx, req.Name, 0); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO zones(name, is_dmz, note) VALUES (?, ?, ?)`,
		req.Name, req.DMZ, nullStr(req.Note))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "zone", ObjectID: &id, Action: "Thêm zone", New: req.audit()}); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateZone sửa tên / DMZ / ghi chú zone (Vận hành).
func UpdateZone(ctx context.Context, d *db.DB, actor audit.Actor, id int64, req ZoneSave) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateZone(ctx, tx, actor, id, req) })
}

func updateZone(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, req ZoneSave) error {
	if err := req.normalize(); err != nil {
		return err
	}
	var old ZoneSave
	var note sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT name, is_dmz, note FROM zones WHERE id = ?`, id).
		Scan(&old.Name, &old.DMZ, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	old.Note = note.String
	if old == req {
		return nil
	}
	if req.DMZ && !old.DMZ {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM vlans WHERE zone_id = ? AND is_public = 1`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ruleErr("Zone %s có %d VLAN Public: VLAN Public không thuộc zone DMZ được, hãy đổi zone các VLAN đó trước", old.Name, n)
		}
	}
	if err := zoneNameTaken(ctx, tx, req.Name, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE zones SET name = ?, is_dmz = ?, note = ? WHERE id = ?`,
		req.Name, req.DMZ, nullStr(req.Note), id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "zone", ObjectID: &id, Action: "Sửa zone", Old: old.audit(), New: req.audit()}); err != nil {
		return err
	}
	return nil
}

// DeleteZone xóa zone không còn VLAN / subnet nào (Vận hành).
func DeleteZone(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, `SELECT name FROM zones WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var n, nv int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ip_ranges WHERE zone_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM vlans WHERE zone_id = ?`, id).Scan(&nv); err != nil {
		return err
	}
	if nv > 0 {
		return ruleErr("Zone %s còn %d VLAN: chuyển các VLAN sang zone khác hoặc Public rồi mới xóa", name, nv)
	}
	if n > 0 {
		return ruleErr("Zone %s còn %d subnet: chuyển các subnet sang zone khác rồi mới xóa", name, n)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM zones WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "zone", ObjectID: &id, Action: "Xóa zone", Old: map[string]any{"tên": name}}); err != nil {
		return err
	}
	return tx.Commit()
}

// IsReservedZoneName: "Public" không phải zone (là thuộc tính của VLAN) nên không đặt làm tên zone.
func IsReservedZoneName(name string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(name), " "), "public")
}
