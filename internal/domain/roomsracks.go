package domain

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Giới hạn khi quản lý DC/Hall và rack.
const (
	maxCodeLen   = 32
	DefaultRackU = 42
	MaxRackU     = 60
	MaxBulkRacks = 200
	roomKindDC   = "DC"
	roomKindHall = "Hall"
)

// cleanCode chuẩn hóa mã DC/Hall hoặc rack: không rỗng, không khoảng trắng, không dấu chấm
// (dấu chấm dùng để ghép tọa độ L03_01.F12.U4).
func cleanCode(code, what string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ruleErr("Mã %s không được để trống", what)
	}
	if utf8.RuneCountInString(code) > maxCodeLen {
		return "", ruleErr("Mã %s dài quá %d ký tự", what, maxCodeLen)
	}
	for _, r := range code {
		if unicode.IsSpace(r) || r == '.' {
			return "", ruleErr("Mã %s %q không được chứa khoảng trắng hoặc dấu chấm", what, code)
		}
	}
	return code, nil
}

// ----- DC/Hall -----

// RoomRow là một DC/Hall trong màn Settings.
type RoomRow struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Kind        string `json:"kind"`
	BuildingID  int64  `json:"buildingId"`
	Building    string `json:"building"`
	SiteID      int64  `json:"siteId"`
	Site        string `json:"site"`
	RackCount   int    `json:"rackCount"`
	ServerCount int    `json:"serverCount"`
}

// ListRooms trả về mọi DC/Hall kèm số rack và số server đang đặt.
func ListRooms(ctx context.Context, q Querier) ([]RoomRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT rm.id, rm.code, rm.kind, b.id, `+buildingLabelB+`, s.id, s.name,
       (SELECT count(*) FROM racks k WHERE k.room_id = rm.id),
       (SELECT count(*) FROM servers sv JOIN racks k ON k.id = sv.rack_id WHERE k.room_id = rm.id)
  FROM rooms rm JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id
 ORDER BY s.name, b.name, rm.code`)
	if err != nil {
		return nil, err
	}
	out := []RoomRow{}
	for rows.Next() {
		var r RoomRow
		if err := rows.Scan(&r.ID, &r.Code, &r.Kind, &r.BuildingID, &r.Building, &r.SiteID, &r.Site, &r.RackCount, &r.ServerCount); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	return out, closeRows(rows)
}

// RoomInput là dữ liệu thêm/sửa DC/Hall.
type RoomInput struct {
	Code       string `json:"code"`
	Kind       string `json:"kind"`
	BuildingID int64  `json:"buildingId"`
}

func (in RoomInput) clean() (RoomInput, error) {
	code, err := cleanCode(in.Code, "DC/Hall")
	if err != nil {
		return in, err
	}
	in.Code = code
	if in.Kind != roomKindDC && in.Kind != roomKindHall {
		return in, ruleErr("Loại phải là DC hoặc Hall")
	}
	return in, nil
}

func buildingLabel(ctx context.Context, tx *sql.Tx, id int64) (string, error) {
	var name, site string
	err := tx.QueryRowContext(ctx,
		`SELECT b.name, s.name FROM buildings b JOIN sites s ON s.id = b.site_id WHERE b.id = ?`, id).Scan(&name, &site)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ruleErr("Building không tồn tại")
	}
	return site + " / " + name, err
}

func checkRoomCodeFree(ctx context.Context, tx *sql.Tx, code string, exceptID int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM rooms WHERE code = ? AND id <> ?`, code, exceptID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ruleErr("Đã có DC/Hall mã %q", code)
	}
	return nil
}

// CreateRoom thêm DC/Hall (mã duy nhất toàn hệ thống). Trả về id.
func CreateRoom(ctx context.Context, d *db.DB, actor audit.Actor, in RoomInput) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createRoom(ctx, tx, actor, in); return err })
	return id, err
}

func createRoom(ctx context.Context, tx *sql.Tx, actor audit.Actor, in RoomInput) (int64, error) {
	in, err := in.clean()
	if err != nil {
		return 0, err
	}
	bl, err := buildingLabel(ctx, tx, in.BuildingID)
	if err != nil {
		return 0, err
	}
	if err := checkRoomCodeFree(ctx, tx, in.Code, 0); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO rooms(building_id, code, kind) VALUES (?, ?, ?)`, in.BuildingID, in.Code, in.Kind)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "room", ObjectID: &id, Action: "Thêm DC/Hall",
		New: map[string]any{"mã": in.Code, "loại": in.Kind, "building": bl},
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateRoom đổi mã, loại, building của DC/Hall. Rack và server bên trong đi theo.
func UpdateRoom(ctx context.Context, d *db.DB, actor audit.Actor, id int64, in RoomInput) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateRoom(ctx, tx, actor, id, in) })
}

func updateRoom(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, in RoomInput) error {
	in, err := in.clean()
	if err != nil {
		return err
	}
	var old RoomInput
	err = tx.QueryRowContext(ctx, `SELECT code, kind, building_id FROM rooms WHERE id = ?`, id).Scan(&old.Code, &old.Kind, &old.BuildingID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == in {
		return nil
	}
	oldBL, err := buildingLabel(ctx, tx, old.BuildingID)
	if err != nil {
		return err
	}
	newBL, err := buildingLabel(ctx, tx, in.BuildingID)
	if err != nil {
		return err
	}
	if err := checkRoomCodeFree(ctx, tx, in.Code, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rooms SET code = ?, kind = ?, building_id = ? WHERE id = ?`,
		in.Code, in.Kind, in.BuildingID, id); err != nil {
		return err
	}
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "room", ObjectID: &id, Action: "Sửa DC/Hall",
		Old: map[string]any{"mã": old.Code, "loại": old.Kind, "building": oldBL},
		New: map[string]any{"mã": in.Code, "loại": in.Kind, "building": newBL},
	}); err != nil {
		return err
	}
	return nil
}

// DeleteRoom xóa DC/Hall. Chặn khi còn rack (xóa rack trước).
func DeleteRoom(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var code, kind string
	var bid int64
	err = tx.QueryRowContext(ctx, `SELECT code, kind, building_id FROM rooms WHERE id = ?`, id).Scan(&code, &kind, &bid)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var racks int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM racks WHERE room_id = ?`, id).Scan(&racks); err != nil {
		return err
	}
	if racks > 0 {
		return ruleErr("%s %s còn %d rack, xóa hoặc chuyển rack trước", kind, code, racks)
	}
	if err := clustersAt(ctx, tx, "room_id", id, kind+" "+code); err != nil {
		return err
	}
	bl, err := buildingLabel(ctx, tx, bid)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM rooms WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "room", ObjectID: &id, Action: "Xóa DC/Hall",
		Old: map[string]any{"mã": code, "loại": kind, "building": bl},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ----- Rack -----

// RackRow là một rack trong màn Settings.
type RackRow struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	RoomID      int64   `json:"roomId"`
	Room        string  `json:"room"`
	Building    string  `json:"building"`
	Site        string  `json:"site"`
	UCount      int     `json:"uCount"`
	PowerLimitW float64 `json:"powerLimitW"`
	ServerCount int     `json:"serverCount"`
	SwitchCount int     `json:"switchCount"`
	MaxUsedU    int     `json:"maxUsedU"` // U cao nhất đang có thiết bị (0 = rack trống)
}

const rackMaxUsedSQL = `max(
  coalesce((SELECT max(sv.u_start + m.u_height - 1) FROM servers sv JOIN server_models m ON m.id = sv.model_id
             WHERE sv.rack_id = k.id AND sv.u_start IS NOT NULL), 0),
  coalesce((SELECT max(sm.u_start + sm.u_height - 1) FROM switch_members sm WHERE sm.rack_id = k.id), 0))`

// ListRackRows trả về mọi rack kèm số thiết bị, xếp theo DC/Hall rồi mã.
func ListRackRows(ctx context.Context, q Querier) ([]RackRow, error) {
	rows, err := q.QueryContext(ctx, `
SELECT k.id, k.code, rm.id, rm.code, `+buildingLabelB+`, s.name, k.u_count, k.power_limit_w,
       (SELECT count(*) FROM servers sv WHERE sv.rack_id = k.id),
       (SELECT count(DISTINCT sm.switch_id) FROM switch_members sm WHERE sm.rack_id = k.id),
       `+rackMaxUsedSQL+`
  FROM racks k JOIN rooms rm ON rm.id = k.room_id JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id
 ORDER BY s.name, b.name, rm.code, k.code`)
	if err != nil {
		return nil, err
	}
	out := []RackRow{}
	for rows.Next() {
		var r RackRow
		if err := rows.Scan(&r.ID, &r.Code, &r.RoomID, &r.Room, &r.Building, &r.Site, &r.UCount, &r.PowerLimitW,
			&r.ServerCount, &r.SwitchCount, &r.MaxUsedU); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	return out, closeRows(rows)
}

func cleanRackSpec(uCount int, limitW float64) (int, float64, error) {
	if uCount == 0 {
		uCount = DefaultRackU
	}
	if uCount < 1 || uCount > MaxRackU {
		return 0, 0, ruleErr("Số U của rack phải từ 1 đến %d", MaxRackU)
	}
	if limitW == 0 {
		limitW = DefaultRackLimitW
	}
	if math.IsNaN(limitW) || limitW < 100 || limitW > MaxRackLimitW {
		return 0, 0, ruleErr("Ngưỡng công suất phải từ 100 đến %d W", MaxRackLimitW)
	}
	return uCount, math.Round(limitW), nil
}

func roomCode(ctx context.Context, tx *sql.Tx, id int64) (string, error) {
	var code string
	err := tx.QueryRowContext(ctx, `SELECT code FROM rooms WHERE id = ?`, id).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ruleErr("DC/Hall không tồn tại")
	}
	return code, err
}

// RackUpdate là dữ liệu sửa rack.
type RackUpdate struct {
	Code        string  `json:"code"`
	RoomID      int64   `json:"roomId"`
	UCount      int     `json:"uCount"`
	PowerLimitW float64 `json:"powerLimitW"`
}

// UpdateRack đổi mã, DC/Hall, số U, ngưỡng công suất của rack. Thiết bị trong rack đi theo.
// Chặn giảm số U xuống dưới U cao nhất đang có thiết bị.
func UpdateRack(ctx context.Context, d *db.DB, actor audit.Actor, id int64, in RackUpdate) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateRack(ctx, tx, actor, id, in) })
}

func updateRack(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, in RackUpdate) error {
	code, err := cleanCode(in.Code, "rack")
	if err != nil {
		return err
	}
	uCount, limitW, err := cleanRackSpec(in.UCount, in.PowerLimitW)
	if err != nil {
		return err
	}
	var old RackUpdate
	var maxUsed int
	err = tx.QueryRowContext(ctx, `SELECT k.code, k.room_id, k.u_count, k.power_limit_w, `+rackMaxUsedSQL+` FROM racks k WHERE k.id = ?`, id).
		Scan(&old.Code, &old.RoomID, &old.UCount, &old.PowerLimitW, &maxUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	nw := RackUpdate{Code: code, RoomID: in.RoomID, UCount: uCount, PowerLimitW: limitW}
	if nw.RoomID == 0 {
		nw.RoomID = old.RoomID
	}
	if old == nw {
		return nil
	}
	if uCount < maxUsed {
		return ruleErr("Rack đang có thiết bị tới U%d, không giảm số U xuống %d được", maxUsed, uCount)
	}
	oldRoom, err := roomCode(ctx, tx, old.RoomID)
	if err != nil {
		return err
	}
	newRoom, err := roomCode(ctx, tx, nw.RoomID)
	if err != nil {
		return err
	}
	var dup int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM racks WHERE room_id = ? AND code = ? AND id <> ?`, nw.RoomID, code, id).Scan(&dup); err != nil {
		return err
	}
	if dup > 0 {
		return ruleErr("%s đã có rack %s", newRoom, code)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE racks SET code = ?, room_id = ?, u_count = ?, power_limit_w = ? WHERE id = ?`,
		code, nw.RoomID, uCount, limitW, id); err != nil {
		return err
	}
	if err := checkClusterPlacement(ctx, tx); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "rack", ObjectID: &id, Action: "Sửa rack",
		Old: map[string]any{"mã": old.Code, "DC/Hall": oldRoom, "số U": old.UCount, "ngưỡng W": old.PowerLimitW},
		New: map[string]any{"mã": code, "DC/Hall": newRoom, "số U": uCount, "ngưỡng W": limitW},
	}); err != nil {
		return err
	}
	return nil
}

// DeleteRack xóa rack trống. Chặn khi còn server hoặc switch đặt trong rack.
func DeleteRack(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var code, room string
	var servers, switches int
	err = tx.QueryRowContext(ctx, `
SELECT k.code, rm.code,
       (SELECT count(*) FROM servers sv WHERE sv.rack_id = k.id),
       (SELECT count(*) FROM switch_members sm WHERE sm.rack_id = k.id)
  FROM racks k JOIN rooms rm ON rm.id = k.room_id WHERE k.id = ?`, id).Scan(&code, &room, &servers, &switches)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if servers > 0 || switches > 0 {
		return ruleErr("Rack %s.%s còn %d server, %d switch — chuyển thiết bị đi trước khi xóa", room, code, servers, switches)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM racks WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "rack", ObjectID: &id, Action: "Xóa rack",
		Old: map[string]any{"mã": code, "DC/Hall": room},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ParseRackNumbers đọc chuỗi số rack kiểu chọn trang in: "1,3,5", "3-10", "1, 4-6 9".
// Phân cách bằng dấu phẩy, chấm phẩy hoặc khoảng trắng. Số có số 0 đứng đầu giữ độ rộng ("01-03" → 01,02,03).
// Bỏ số trùng, giữ thứ tự nhập.
func ParseRackNumbers(spec string) ([]string, error) {
	fields := strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })
	// Cho phép khoảng trắng quanh dấu gạch: "3 - 10".
	var tokens []string
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		switch {
		case f == "-" && len(tokens) > 0 && i+1 < len(fields):
			tokens[len(tokens)-1] += "-" + fields[i+1]
			i++
		case strings.HasSuffix(f, "-") && i+1 < len(fields):
			tokens = append(tokens, f+fields[i+1])
			i++
		case strings.HasPrefix(f, "-") && len(tokens) > 0:
			tokens[len(tokens)-1] += f
		default:
			tokens = append(tokens, f)
		}
	}
	if len(tokens) == 0 {
		return nil, ruleErr("Chưa nhập số rack (ví dụ 1,3,5 hoặc 3-10)")
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(s string) error {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
		if len(out) > MaxBulkRacks {
			return ruleErr("Tối đa %d rack mỗi lần", MaxBulkRacks)
		}
		return nil
	}
	num := func(s string) (int, int, bool) {
		if s == "" || len(s) > 6 {
			return 0, 0, false
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || strings.ContainsAny(s, "+-") {
			return 0, 0, false
		}
		width := 0
		if len(s) > 1 && s[0] == '0' {
			width = len(s)
		}
		return n, width, true
	}
	format := func(n, width int) string {
		s := strconv.Itoa(n)
		for len(s) < width {
			s = "0" + s
		}
		return s
	}
	for _, t := range tokens {
		a, b, isRange := strings.Cut(t, "-")
		from, width, ok := num(a)
		if !ok {
			return nil, ruleErr("Không hiểu %q — chỉ dùng số, dấu phẩy và dấu gạch (ví dụ 1,3,5 hoặc 3-10)", t)
		}
		if !isRange {
			if err := add(format(from, width)); err != nil {
				return nil, err
			}
			continue
		}
		to, _, ok := num(b)
		if !ok || to < from {
			return nil, ruleErr("Khoảng %q không hợp lệ (số đầu phải ≤ số cuối)", t)
		}
		if to-from >= MaxBulkRacks {
			return nil, ruleErr("Tối đa %d rack mỗi lần", MaxBulkRacks)
		}
		for n := from; n <= to; n++ {
			if err := add(format(n, width)); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// RackBulkCreate là dữ liệu tạo nhanh nhiều rack: dãy (tiền tố) + chuỗi số.
type RackBulkCreate struct {
	RoomID      int64   `json:"roomId"`
	Prefix      string  `json:"prefix"`  // dãy, ví dụ "F"
	Numbers     string  `json:"numbers"` // ví dụ "1,3,5" hoặc "3-10"
	UCount      int     `json:"uCount"`
	PowerLimitW float64 `json:"powerLimitW"`
}

// RackBulkResult cho biết rack nào được tạo, rack nào đã có nên bỏ qua.
type RackBulkResult struct {
	Created []string `json:"created"`
	Skipped []string `json:"skipped"`
}

// CreateRacks tạo nhiều rack trong một DC/Hall. Rack đã có thì bỏ qua (không lỗi).
func CreateRacks(ctx context.Context, d *db.DB, actor audit.Actor, in RackBulkCreate) (RackBulkResult, error) {
	res := RackBulkResult{Created: []string{}, Skipped: []string{}}
	prefix := strings.TrimSpace(in.Prefix)
	nums, err := ParseRackNumbers(in.Numbers)
	if err != nil {
		return res, err
	}
	codes := make([]string, len(nums))
	for i, n := range nums {
		if codes[i], err = cleanCode(prefix+n, "rack"); err != nil {
			return res, err
		}
	}
	uCount, limitW, err := cleanRackSpec(in.UCount, in.PowerLimitW)
	if err != nil {
		return res, err
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	room, err := roomCode(ctx, tx, in.RoomID)
	if err != nil {
		return res, err
	}
	for _, code := range codes {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM racks WHERE room_id = ? AND code = ?`, in.RoomID, code).Scan(&n); err != nil {
			return res, err
		}
		if n > 0 {
			res.Skipped = append(res.Skipped, code)
			continue
		}
		if _, err := insertRack(ctx, tx, actor, in.RoomID, room, code, uCount, limitW); err != nil {
			return res, err
		}
		res.Created = append(res.Created, code)
	}
	return res, tx.Commit()
}

// insertRack thêm một rack (mã, số U, ngưỡng đã chuẩn hóa; chưa kiểm trùng) và ghi lịch sử.
func insertRack(ctx context.Context, tx *sql.Tx, actor audit.Actor, roomID int64, room, code string, uCount int, limitW float64) (int64, error) {
	r, err := tx.ExecContext(ctx, `INSERT INTO racks(room_id, code, u_count, power_limit_w) VALUES (?, ?, ?, ?)`,
		roomID, code, uCount, limitW)
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "rack", ObjectID: &id, Action: "Thêm rack",
		New: map[string]any{"mã": code, "DC/Hall": room, "số U": uCount, "ngưỡng W": limitW},
	})
}
