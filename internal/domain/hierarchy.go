package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Phân bậc vị trí (quyết định 2026-12-04): Site → Building → DC/Hall → Rack.
//   - Đối tượng gắn vị trí ở cấp nào thì chỉ lưu cấp thấp nhất; cấp trên suy ra từ cấp dưới.
//   - Chọn cấp dưới thì cấp trên (nếu gửi kèm) phải chứa nó.
//   - Thiết bị bên trong (switch của cụm) không được nằm ngoài vị trí đã khai báo của đối tượng chứa nó.

// LocationPick là lựa chọn Site / Building / DC/Hall từ form (nil = không chọn cấp đó).
type LocationPick struct {
	SiteID     *int64 `json:"siteId"`
	BuildingID *int64 `json:"buildingId"`
	RoomID     *int64 `json:"roomId"`
}

// locationLevel là vị trí đã chuẩn hóa: đúng một cột khác NULL (cấp thấp nhất), hoặc không cột nào.
type locationLevel struct {
	site, building, room sql.NullInt64
	label                string // "HCM / B1 / L03_01", "" khi không khai báo
}

func idOf(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// resolveLocation kiểm phân bậc và trả về cấp thấp nhất được chọn.
func resolveLocation(ctx context.Context, tx *sql.Tx, p LocationPick) (locationLevel, error) {
	site, building, room := idOf(p.SiteID), idOf(p.BuildingID), idOf(p.RoomID)
	var out locationLevel
	switch {
	case room != 0:
		var code, bname, sname string
		var bid, sid int64
		err := tx.QueryRowContext(ctx, `
SELECT rm.code, b.id, b.name, s.id, s.name FROM rooms rm JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id
 WHERE rm.id = ?`, room).Scan(&code, &bid, &bname, &sid, &sname)
		if errors.Is(err, sql.ErrNoRows) {
			return out, ruleErr("DC/Hall không tồn tại, hãy tải lại trang")
		}
		if err != nil {
			return out, err
		}
		if building != 0 && building != bid {
			return out, ruleErr("DC/Hall %s không thuộc building đã chọn (thuộc %s)", code, bname)
		}
		if site != 0 && site != sid {
			return out, ruleErr("DC/Hall %s không thuộc site đã chọn (thuộc %s)", code, sname)
		}
		out.room = sql.NullInt64{Int64: room, Valid: true}
		out.label = sname + " / " + bname + " / " + code
	case building != 0:
		var bname, sname string
		var sid int64
		err := tx.QueryRowContext(ctx, `SELECT b.name, s.id, s.name FROM buildings b JOIN sites s ON s.id = b.site_id WHERE b.id = ?`, building).
			Scan(&bname, &sid, &sname)
		if errors.Is(err, sql.ErrNoRows) {
			return out, ruleErr("Building không tồn tại, hãy tải lại trang")
		}
		if err != nil {
			return out, err
		}
		if site != 0 && site != sid {
			return out, ruleErr("Building %s không thuộc site đã chọn (thuộc %s)", bname, sname)
		}
		out.building = sql.NullInt64{Int64: building, Valid: true}
		out.label = sname + " / " + bname
	case site != 0:
		var sname string
		err := tx.QueryRowContext(ctx, `SELECT name FROM sites WHERE id = ?`, site).Scan(&sname)
		if errors.Is(err, sql.ErrNoRows) {
			return out, ruleErr("Site không tồn tại, hãy tải lại trang")
		}
		if err != nil {
			return out, err
		}
		out.site = sql.NullInt64{Int64: site, Valid: true}
		out.label = sname
	}
	return out, nil
}

// clusterLocationSQL nối vị trí khai báo của cụm c: crm (DC/Hall), cb (building), cs (site) — suy cấp trên từ cấp dưới.
const clusterLocationSQL = `
  LEFT JOIN rooms crm ON crm.id = c.room_id
  LEFT JOIN buildings cb ON cb.id = coalesce(c.building_id, crm.building_id)
  LEFT JOIN sites cs ON cs.id = coalesce(c.site_id, cb.site_id)`

// checkClusterPlacement chặn khi có switch nằm ngoài vị trí khai báo của cụm (gọi trước commit ở mọi thao tác
// đổi vị trí cụm, đặt switch, đổi cụm của switch, chuyển rack / DC/Hall / building).
func checkClusterPlacement(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `
SELECT DISTINCT c.name, sw.name, rm.code || '.' || rk.code,
       cs.name || coalesce(' / ' || cb.name, '') || coalesce(' / ' || crm.code, '')
  FROM switch_clusters c `+clusterLocationSQL+`
  JOIN switches sw ON sw.cluster_id = c.id
  JOIN switch_members m ON m.switch_id = sw.id
  JOIN racks rk ON rk.id = m.rack_id
  JOIN rooms rm ON rm.id = rk.room_id
  JOIN buildings b ON b.id = rm.building_id
 WHERE (c.room_id IS NOT NULL AND rm.id <> c.room_id)
    OR (c.building_id IS NOT NULL AND b.id <> c.building_id)
    OR (c.site_id IS NOT NULL AND b.site_id <> c.site_id)
 ORDER BY c.name, sw.name LIMIT 6`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bad []string
	var first string
	for rows.Next() {
		var cl, sw, at, loc string
		if err := rows.Scan(&cl, &sw, &at, &loc); err != nil {
			return err
		}
		if first == "" {
			first = fmt.Sprintf("cụm %s đặt ở %s", cl, loc)
		}
		bad = append(bad, fmt.Sprintf("%s (%s, %s)", sw, cl, at))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(bad) == 0 {
		return nil
	}
	more := ""
	if len(bad) > 5 {
		bad, more = bad[:5], ", …"
	}
	return ruleErr("Switch nằm ngoài vị trí của cụm (%s): %s%s. Đổi vị trí cụm hoặc chuyển switch trước",
		first, strings.Join(bad, ", "), more)
}

// clustersAt chặn xóa site / building / DC/Hall đang là vị trí khai báo của cụm switch.
func clustersAt(ctx context.Context, tx *sql.Tx, column string, id int64, what string) error {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM switch_clusters WHERE `+column+` = ? ORDER BY name`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(names) > 0 {
		return ruleErr("%s đang là vị trí của cụm switch %s: đổi vị trí cụm trước khi xóa", what, strings.Join(names, ", "))
	}
	return nil
}
