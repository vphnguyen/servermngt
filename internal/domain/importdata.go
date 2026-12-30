package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// Nhập lại file Excel (template) đã điền.
//
// Quy ước ô:
//   - Ô trống: giữ nguyên giá trị đang có (dòng cập nhật) / không có giá trị (dòng thêm mới).
//   - Ô chỉ có ClearMark ("-"): xóa giá trị (chỉ áp dụng cho trường không bắt buộc).
//
// Server khớp theo serial, range khớp theo CIDR. Có bất kỳ dòng lỗi nào thì không lưu gì.
// Import KHÔNG chuyển vị trí, khôi phục hay đổi model server (các thao tác này có tác động
// tới dây và IP, phải làm ở màn hình riêng để xem tác động trước).

// ClearMark: ô chỉ chứa dấu này nghĩa là xóa giá trị.
const ClearMark = "-"

// MaxImportRows giới hạn số dòng mỗi sheet trong một lần import.
const MaxImportRows = 5000

// Giá trị cột "Gắn với" của range ngoài tên cụm switch.
const (
	LinkTextUnlinked = "Chưa gắn"
	LinkTextAnycast  = "Anycast"
	LinkTextParent   = "Dải mẹ"
)

// Trạng thái range hợp lệ (khớp CHECK trong ip_ranges).
var RangeStatuses = []string{"Đang dùng", "Dự định", "Không còn dùng"}

// LinkText chuyển (link, cluster) trong DB thành giá trị cột "Gắn với".
func LinkText(link string, cluster *string) string {
	switch link {
	case "Cluster":
		if cluster != nil {
			return *cluster
		}
	case "Unlinked":
		return LinkTextUnlinked
	case "Anycast":
		return LinkTextAnycast
	case "Parent":
		return LinkTextParent
	}
	return ""
}

// ImportServer là một dòng của sheet Server (giá trị thô, đã trim).
type ImportServer struct {
	Row      int    `json:"row"`
	Serial   string `json:"serial"`
	Model    string `json:"model"`
	Group    string `json:"group"`
	Function string `json:"function"`
	Note     string `json:"note"`
	Room     string `json:"room"` // DC/Hall
	Rack     string `json:"rack"`
	U        string `json:"u"` // U bắt đầu
}

// ImportRange là một dòng của sheet Range (giá trị thô, đã trim).
type ImportRange struct {
	Row     int    `json:"row"`
	CIDR    string `json:"cidr"`
	Parent  string `json:"parent"`
	VLAN    string `json:"vlan"`
	Kind    string `json:"kind"`
	Zone    string `json:"zone"`
	Link    string `json:"link"`
	Gateway string `json:"gateway"`
	Status  string `json:"status"`
	Purpose string `json:"purpose"`
	Ticket  string `json:"ticket"`
	Note    string `json:"note"`
	// CreatedOn: ngày tạo YYYY-MM-DD (cũng nhận DD/MM/YYYY); trống với subnet mới = hôm nay. Chỉ có trên web, chưa có cột Excel.
	CreatedOn string `json:"createdOn"`
}

// ImportData là nội dung đã đọc từ file.
type ImportData struct {
	Servers []ImportServer
	Ranges  []ImportRange
	// Sheets: các sheet mới (ExtraSheets) theo tên sheet.
	Sheets map[string][]SheetRow
	// AllowUpdate: người dùng đã tick "Cho phép cập nhật server đã có". Tắt thì dòng Server trùng serial
	// (có thay đổi) hoặc trùng vị trí server đang có đều là lỗi. Bật thì trùng serial → cập nhật (kể cả chuyển
	// vị trí / khôi phục, quy tắc 6, 7); trùng đúng vị trí (DC/Hall + Rack + U bắt đầu) → đổi serial server ở đó.
	AllowUpdate bool
}

// AllowUpdateHint nhắc ô tick trên màn nhập Excel, dùng trong lời báo lỗi.
const AllowUpdateHint = "tick \"Cho phép cập nhật server đã có\" để cập nhật"

// Hành động của một dòng import.
const (
	ImportCreate    = "Thêm"
	ImportUpdate    = "Cập nhật"
	ImportUnchanged = "Không đổi"
	ImportError     = "Lỗi"
)

// ImportRowResult là kết quả kiểm tra một dòng.
type ImportRowResult struct {
	Sheet   string   `json:"sheet"` // Server | Range
	Row     int      `json:"row"`   // số dòng trong Excel
	Key     string   `json:"key"`   // serial hoặc CIDR
	Action  string   `json:"action"`
	Changes []string `json:"changes"`
	Errors  []string `json:"errors"`
}

// ImportSummary đếm số dòng theo hành động.
type ImportSummary struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Errors    int `json:"errors"`
}

// ImportResult là kết quả xem trước / lưu.
type ImportResult struct {
	Servers   ImportSummary     `json:"servers"`
	Ranges    ImportSummary     `json:"ranges"`
	Sheets    []SheetSummary    `json:"sheets"` // mọi sheet có dữ liệu, theo SheetOrder (gồm cả Server, Range)
	Rows      []ImportRowResult `json:"rows"`   // chỉ dòng có thay đổi hoặc lỗi
	Saved     bool              `json:"saved"`
	ZonesNew  []string          `json:"zonesNew"`  // zone sẽ được tạo
	RacksOver []RackPowerChange `json:"racksOver"` // rack vượt ngưỡng sau khi thêm server
}

// HasErrors cho biết có dòng lỗi.
func (r ImportResult) HasErrors() bool { return r.total().Errors > 0 }

// total cộng tổng kết mọi sheet.
func (r ImportResult) total() ImportSummary {
	var t ImportSummary
	for _, s := range r.Sheets {
		t.Created += s.Created
		t.Updated += s.Updated
		t.Unchanged += s.Unchanged
		t.Errors += s.Errors
	}
	return t
}

func (s *ImportSummary) count(action string) {
	switch action {
	case ImportCreate:
		s.Created++
	case ImportUpdate:
		s.Updated++
	case ImportUnchanged:
		s.Unchanged++
	case ImportError:
		s.Errors++
	}
}

// PreviewImport kiểm tra và tính kết quả import mà không ghi gì.
func PreviewImport(ctx context.Context, d *db.DB, actor audit.Actor, data ImportData) (ImportResult, error) {
	return runImport(ctx, d, actor, data, false, srcExcel)
}

// ApplyImport lưu import. Có dòng lỗi → không lưu, trả RuleError kèm kết quả.
func ApplyImport(ctx context.Context, d *db.DB, actor audit.Actor, data ImportData) (ImportResult, error) {
	return runImport(ctx, d, actor, data, true, srcExcel)
}

// PreviewSaveRanges kiểm tra việc thêm / sửa subnet trên web (cùng quy tắc với import) mà không ghi gì.
func PreviewSaveRanges(ctx context.Context, d *db.DB, actor audit.Actor, rows []ImportRange) (ImportResult, error) {
	return runImport(ctx, d, actor, ImportData{Ranges: rows}, false, srcWeb)
}

// SaveRanges thêm / sửa subnet trên web: mỗi dòng theo CIDR, ô trống = giữ nguyên, ClearMark = xóa giá trị.
func SaveRanges(ctx context.Context, d *db.DB, actor audit.Actor, rows []ImportRange) (ImportResult, error) {
	return runImport(ctx, d, actor, ImportData{Ranges: rows}, true, srcWeb)
}

// importSource phân biệt import Excel với thêm / sửa subnet trên web: cùng quy tắc, khác nhãn lịch sử và lời báo.
type importSource struct {
	suffix  string // gắn sau hành động trong lịch sử từng đối tượng
	action  string // dòng lịch sử tổng ("" = không ghi)
	empty   string // báo khi không có dòng nào
	noop    string // báo khi không có thay đổi
	fixHint string // cách sửa khi còn lỗi
}

var (
	srcExcel = importSource{" (import Excel)", "Import Excel",
		"File không có dòng dữ liệu nào ở các sheet nhập liệu", "File không có thay đổi nào so với dữ liệu hiện tại", "sửa file rồi tải lên lại"}
	srcWeb = importSource{"", "",
		"Chưa có subnet nào", "Không có thay đổi nào so với dữ liệu hiện tại", "sửa rồi thử lại"}
)

func runImport(ctx context.Context, d *db.DB, actor audit.Actor, data ImportData, commit bool, src importSource) (ImportResult, error) {
	res := ImportResult{Rows: []ImportRowResult{}, Sheets: []SheetSummary{}, ZonesNew: []string{}, RacksOver: []RackPowerChange{}}
	total, most := data.rowCount()
	if total == 0 {
		return res, ruleErr("%s", src.empty)
	}
	if most > MaxImportRows {
		return res, ruleErr("Mỗi sheet tối đa %d dòng", MaxImportRows)
	}
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	before, err := rackPowerMap(ctx, tx)
	if err != nil {
		return res, err
	}
	imp := &importer{ctx: ctx, tx: tx, actor: actor, res: &res, suffix: src.suffix, allowUpdate: data.AllowUpdate,
		counts: map[string]*ImportSummary{}}
	// Theo SheetOrder: đối tượng được tham chiếu (vị trí, model, cụm, VLAN...) đi trước.
	handlers := map[string]func([]SheetRow) error{
		SheetSite: imp.sheetSites, SheetBuilding: imp.sheetBuildings, SheetRoom: imp.sheetRooms, SheetRack: imp.sheetRacks,
		SheetZone: imp.sheetZones, SheetVLAN: imp.sheetVLANs, SheetCluster: imp.sheetClusters,
		SheetSwitchModel: imp.sheetSwitchModels, SheetServerModel: imp.sheetServerModels, SheetModelPort: imp.sheetModelPorts,
		SheetSwitch: imp.sheetSwitches, SheetSwitchPort: imp.sheetSwitchPorts, SheetCable: imp.sheetCables, SheetIP: imp.sheetIPs,
	}
	for _, name := range SheetOrder {
		var err error
		switch name {
		case SheetRange:
			err = imp.ranges(data.Ranges)
		case SheetServer:
			err = imp.servers(data.Servers)
		default:
			if rows := data.Sheets[name]; len(rows) > 0 {
				err = handlers[name](rows)
			}
		}
		if err != nil {
			return res, err
		}
	}
	after, err := rackPowerMap(ctx, tx)
	if err != nil {
		return res, err
	}
	res.RacksOver = racksNewlyOver(before, after)
	if res.RacksOver == nil {
		res.RacksOver = []RackPowerChange{}
	}
	for _, name := range SheetOrder {
		if s, ok := imp.counts[name]; ok {
			res.Sheets = append(res.Sheets, SheetSummary{Sheet: name, ImportSummary: *s})
		}
	}
	sort.SliceStable(res.Rows, func(a, b int) bool {
		if ia, ib := sheetIndex(res.Rows[a].Sheet), sheetIndex(res.Rows[b].Sheet); ia != ib {
			return ia < ib
		}
		return res.Rows[a].Row < res.Rows[b].Row
	})

	if !commit {
		return res, nil
	}
	t := res.total()
	if t.Errors > 0 {
		return res, ruleErr("Không lưu được: còn %d dòng lỗi, %s", t.Errors, src.fixHint)
	}
	if t.Created+t.Updated == 0 {
		return res, ruleErr("%s", src.noop)
	}
	if src.action != "" {
		summary := map[string]any{}
		for _, s := range res.Sheets {
			summary[strings.ToLower(s.Sheet)] = s.vi()
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			Actor: actor, ObjectType: "import", Action: src.action, New: summary,
		}); err != nil {
			return res, err
		}
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	res.Saved = true
	return res, nil
}

type importer struct {
	ctx    context.Context
	tx     *sql.Tx
	actor  audit.Actor
	res    *ImportResult
	suffix string // " (import Excel)" hoặc "" khi sửa trên web
	// allowUpdate: xem ImportData.AllowUpdate
	allowUpdate bool
	counts      map[string]*ImportSummary // tổng kết theo sheet
}

func (im *importer) add(r ImportRowResult) {
	if len(r.Errors) > 0 {
		r.Action = ImportError
	}
	if r.Changes == nil {
		r.Changes = []string{}
	}
	if r.Errors == nil {
		r.Errors = []string{}
	}
	switch r.Sheet {
	case SheetServer:
		im.res.Servers.count(r.Action)
	case SheetRange:
		im.res.Ranges.count(r.Action)
	}
	s := im.counts[r.Sheet]
	if s == nil {
		s = &ImportSummary{}
		im.counts[r.Sheet] = s
	}
	s.count(r.Action)
	if r.Action != ImportUnchanged {
		im.res.Rows = append(im.res.Rows, r)
	}
}

func (im *importer) record(objType string, id int64, action string, oldV, newV any) error {
	return audit.Record(im.ctx, im.tx, audit.Entry{Actor: im.actor, ObjectType: objType, ObjectID: &id, Action: action, Old: oldV, New: newV})
}

// textField áp quy ước ô cho trường chữ không bắt buộc: trả về giá trị mới và có đổi hay không.
func textField(cell string, cur string) (string, bool) {
	switch cell {
	case "":
		return cur, false
	case ClearMark:
		return "", cur != ""
	}
	return cell, cell != cur
}

func change(label, oldV, newV string) string {
	show := func(s string) string {
		if s == "" {
			return "(trống)"
		}
		return s
	}
	return fmt.Sprintf("%s: %s → %s", label, show(oldV), show(newV))
}

// ---------- Server ----------

type rackRef struct {
	id     int64
	label  string
	uCount int
}

func (im *importer) servers(rows []ImportServer) error {
	if len(rows) == 0 {
		return nil
	}
	ctx, tx := im.ctx, im.tx

	models := map[string]struct {
		id      int64
		name    string
		uHeight int
	}{}
	mr, err := tx.QueryContext(ctx, `SELECT id, name, u_height FROM server_models`)
	if err != nil {
		return err
	}
	for mr.Next() {
		var id int64
		var name string
		var h int
		if err := mr.Scan(&id, &name, &h); err != nil {
			mr.Close()
			return err
		}
		models[strings.ToLower(name)] = struct {
			id      int64
			name    string
			uHeight int
		}{id, name, h}
	}
	if err := closeRows(mr); err != nil {
		return err
	}

	racks := map[string]rackRef{} // "l03_01.f12"
	rr, err := tx.QueryContext(ctx, `SELECT r.id, rm.code, r.code, r.u_count FROM racks r JOIN rooms rm ON rm.id = r.room_id`)
	if err != nil {
		return err
	}
	for rr.Next() {
		var ref rackRef
		var room, code string
		if err := rr.Scan(&ref.id, &room, &code, &ref.uCount); err != nil {
			rr.Close()
			return err
		}
		ref.label = room + "." + code
		racks[strings.ToLower(ref.label)] = ref
	}
	if err := closeRows(rr); err != nil {
		return err
	}

	units, err := loadUnitItems(ctx, tx)
	if err != nil {
		return err
	}

	seen := map[string]int{}
	for _, in := range rows {
		r := ImportRowResult{Sheet: "Server", Row: in.Row, Key: in.Serial}
		if in.Serial == "" {
			r.Errors = append(r.Errors, "Thiếu serial")
			im.add(r)
			continue
		}
		key := strings.ToLower(in.Serial)
		if first, dup := seen[key]; dup {
			r.Errors = append(r.Errors, fmt.Sprintf("Serial trùng với dòng %d", first))
			im.add(r)
			continue
		}
		seen[key] = in.Row

		var (
			id                 int64
			serial, model      string
			group, fn, note    sql.NullString
			rackID, uStart     sql.NullInt64
			manual             sql.NullString
			roomCode, rackCode sql.NullString
		)
		err := tx.QueryRowContext(ctx, `
SELECT s.id, s.serial, m.name, s.group_name, s.function_name, s.note, s.rack_id, s.u_start, s.manual_status, rm.code, r.code
  FROM servers s JOIN server_models m ON m.id = s.model_id
  LEFT JOIN racks r ON r.id = s.rack_id LEFT JOIN rooms rm ON rm.id = r.room_id
 WHERE lower(s.serial) = lower(?)`, in.Serial).
			Scan(&id, &serial, &model, &group, &fn, &note, &rackID, &uStart, &manual, &roomCode, &rackCode)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			done, err := im.renameAt(in, &r, racks, &units)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			if err := im.createServer(in, &r, models, racks, &units); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			r.Key = serial
			retired := !rackID.Valid || manual.String == StatusRetired
			// Model: chỉ chấp nhận khi trùng giá trị hiện có (đổi model ảnh hưởng mọi server cùng model, quy tắc 8).
			if in.Model != "" && !strings.EqualFold(in.Model, model) {
				r.Errors = append(r.Errors, fmt.Sprintf("Đổi model (%s → %s) không làm qua import: dùng \"Đổi hàng loạt\" ở màn Server để xem tác động", model, in.Model))
			}
			// Vị trí khác hiện tại → chuyển server (hoặc khôi phục nếu đã thu hồi), chỉ khi được phép cập nhật.
			var move *Placement
			if in.Room != "" || in.Rack != "" || in.U != "" {
				same := !retired && strings.EqualFold(in.Room, roomCode.String) && strings.EqualFold(in.Rack, rackCode.String) &&
					in.U == strconv.FormatInt(uStart.Int64, 10)
				if !same {
					p, errs := importPlacement(in, racks)
					r.Errors = append(r.Errors, errs...)
					if len(errs) == 0 {
						move = &p
					}
				}
			}
			newGroup, gc := textField(in.Group, group.String)
			newFn, fc := textField(in.Function, fn.String)
			newNote, nc := textField(in.Note, note.String)
			if len(r.Errors) > 0 {
				im.add(r)
				continue
			}
			if !gc && !fc && !nc && move == nil {
				r.Action = ImportUnchanged
				im.add(r)
				continue
			}
			oldV, newV := map[string]any{}, map[string]any{}
			if gc {
				r.Changes = append(r.Changes, change("Nhóm", group.String, newGroup))
				oldV["nhóm"], newV["nhóm"] = group.String, newGroup
			}
			if fc {
				r.Changes = append(r.Changes, change("Function", fn.String, newFn))
				oldV["function"], newV["function"] = fn.String, newFn
			}
			if nc {
				r.Changes = append(r.Changes, change("Ghi chú", note.String, newNote))
				oldV["ghi chú"], newV["ghi chú"] = note.String, newNote
			}
			if !im.allowUpdate {
				what := r.Changes
				if move != nil {
					what = append([]string{"đổi vị trí"}, what...)
				}
				r.Errors = append(r.Errors, fmt.Sprintf("Serial %s đã có trong hệ thống (%s): %s", serial, strings.Join(what, "; "), AllowUpdateHint))
				r.Changes = nil
				im.add(r)
				continue
			}
			if move != nil {
				imp := newPlaceImpact()
				var err error
				if retired {
					err = restoreServer(ctx, tx, im.actor, id, *move, &imp)
				} else {
					err = moveServer(ctx, tx, im.actor, id, *move, &imp)
				}
				var re *RuleError
				switch {
				case errors.As(err, &re):
					r.Errors = append(r.Errors, re.Msg)
				case err != nil:
					return err
				}
				r.Errors = append(r.Errors, imp.Blocks...)
				if len(r.Errors) > 0 {
					r.Changes = nil
					im.add(r)
					continue
				}
				moved := []string{change("Vị trí", imp.From, imp.To)}
				if retired {
					moved = []string{"Khôi phục server thu hồi tại " + imp.To + " (khai báo lại dây, IP sau)"}
				}
				if n := len(imp.IPsDeleted); n > 0 {
					moved = append(moved, fmt.Sprintf("Xóa %d IP: %s", n, strings.Join(imp.IPsDeleted, ", ")))
				}
				if n := len(imp.CablesRemoved); n > 0 {
					moved = append(moved, fmt.Sprintf("Gỡ %d dây", n))
				}
				r.Changes = append(moved, r.Changes...)
				// Vị trí đã đổi trong transaction → các dòng sau kiểm tra chồng U theo vị trí mới.
				if units, err = loadUnitItems(ctx, tx); err != nil {
					return err
				}
			}
			if gc || fc || nc {
				if _, err := tx.ExecContext(ctx, `UPDATE servers SET group_name = ?, function_name = ?, note = ? WHERE id = ?`,
					nullStr(newGroup), nullStr(newFn), nullStr(newNote), id); err != nil {
					return err
				}
				if err := im.record("server", id, "Sửa"+im.suffix, oldV, newV); err != nil {
					return err
				}
			}
			r.Action = ImportUpdate
			im.add(r)
		}
	}
	return nil
}

// importPlacement đọc DC/Hall + Rack + U bắt đầu của một dòng thành vị trí đích.
func importPlacement(in ImportServer, racks map[string]rackRef) (Placement, []string) {
	if in.Room == "" || in.Rack == "" || in.U == "" {
		return Placement{}, []string{"Đổi vị trí: cần đủ DC/Hall, Rack và U bắt đầu (hoặc để trống cả ba để giữ nguyên)"}
	}
	var errs []string
	rack, ok := racks[strings.ToLower(in.Room+"."+in.Rack)]
	if !ok {
		errs = append(errs, fmt.Sprintf("Rack %s.%s không tồn tại", in.Room, in.Rack))
	}
	u, err := strconv.Atoi(in.U)
	if err != nil || u < 1 {
		errs = append(errs, fmt.Sprintf("U bắt đầu phải là số nguyên ≥ 1, đang là %q", in.U))
	}
	return Placement{RackID: rack.id, UStart: u}, errs
}

// serverAtRow là server đang hoạt động bắt đầu đúng tại vị trí của một dòng import.
type serverAtRow struct {
	id                 int64
	serial, model, loc string
	group, fn, note    sql.NullString
}

// serverAt tìm server đang hoạt động bắt đầu đúng tại DC/Hall + Rack + U của dòng (trùng vị trí).
func (im *importer) serverAt(in ImportServer, racks map[string]rackRef) (serverAtRow, bool, error) {
	var s serverAtRow
	if in.Room == "" || in.Rack == "" || in.U == "" {
		return s, false, nil
	}
	rack, ok := racks[strings.ToLower(in.Room+"."+in.Rack)]
	u, errU := strconv.Atoi(in.U)
	if !ok || errU != nil || u < 1 {
		return s, false, nil
	}
	var h int
	err := im.tx.QueryRowContext(im.ctx, `
SELECT s.id, s.serial, m.name, m.u_height, s.group_name, s.function_name, s.note
  FROM servers s JOIN server_models m ON m.id = s.model_id
 WHERE s.rack_id = ? AND s.u_start = ? AND coalesce(s.manual_status, '') <> ?`, rack.id, u, StatusRetired).
		Scan(&s.id, &s.serial, &s.model, &h, &s.group, &s.fn, &s.note)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	parts := strings.SplitN(rack.label, ".", 2)
	s.loc = FormatLocation(parts[0], parts[1], u, h)
	return s, true, nil
}

// renameAt xử lý dòng có serial mới nhưng trùng đúng vị trí server đang có: được phép cập nhật thì đổi serial
// server đó (ví dụ TMP-... → serial thật) và cập nhật nhóm / function / ghi chú; không thì báo lỗi.
// done = false: không có server nào ở đúng vị trí, xử lý như server mới.
func (im *importer) renameAt(in ImportServer, r *ImportRowResult, racks map[string]rackRef, units *[]UnitItem) (bool, error) {
	cur, found, err := im.serverAt(in, racks)
	if err != nil || !found {
		return false, err
	}
	if strings.EqualFold(in.Serial, ClearMark) {
		r.Errors = append(r.Errors, "Serial không hợp lệ")
	}
	if in.Model != "" && !strings.EqualFold(in.Model, cur.model) {
		r.Errors = append(r.Errors, fmt.Sprintf("%s đang có server %s model %s, khác model %s trong file", cur.loc, cur.serial, cur.model, in.Model))
	}
	if len(r.Errors) == 0 && !im.allowUpdate {
		r.Errors = append(r.Errors, fmt.Sprintf("%s đang có server %s: %s (đổi serial %s → %s)", cur.loc, cur.serial, AllowUpdateHint, cur.serial, in.Serial))
	}
	if len(r.Errors) > 0 {
		im.add(*r)
		return true, nil
	}
	newGroup, gc := textField(in.Group, cur.group.String)
	newFn, fc := textField(in.Function, cur.fn.String)
	newNote, nc := textField(in.Note, cur.note.String)
	oldV := map[string]any{"serial": cur.serial}
	newV := map[string]any{"serial": in.Serial}
	r.Changes = append(r.Changes, change("Serial", cur.serial, in.Serial)+" tại "+cur.loc)
	if gc {
		r.Changes = append(r.Changes, change("Nhóm", cur.group.String, newGroup))
		oldV["nhóm"], newV["nhóm"] = cur.group.String, newGroup
	}
	if fc {
		r.Changes = append(r.Changes, change("Function", cur.fn.String, newFn))
		oldV["function"], newV["function"] = cur.fn.String, newFn
	}
	if nc {
		r.Changes = append(r.Changes, change("Ghi chú", cur.note.String, newNote))
		oldV["ghi chú"], newV["ghi chú"] = cur.note.String, newNote
	}
	isTemp := strings.HasPrefix(strings.ToUpper(in.Serial), "TMP-")
	if _, err := im.tx.ExecContext(im.ctx, `UPDATE servers SET serial = ?, serial_is_temp = ?, group_name = ?, function_name = ?, note = ? WHERE id = ?`,
		in.Serial, isTemp, nullStr(newGroup), nullStr(newFn), nullStr(newNote), cur.id); err != nil {
		return false, err
	}
	if err := im.record("server", cur.id, "Đổi serial"+im.suffix, oldV, newV); err != nil {
		return false, err
	}
	for i := range *units {
		if (*units)[i].Kind == "server" && (*units)[i].ID == cur.id {
			(*units)[i].Label = in.Serial
		}
	}
	r.Action = ImportUpdate
	im.add(*r)
	return true, nil
}

func (im *importer) createServer(in ImportServer, r *ImportRowResult, models map[string]struct {
	id      int64
	name    string
	uHeight int
}, racks map[string]rackRef, units *[]UnitItem) error {
	r.Action = ImportCreate
	if strings.EqualFold(in.Serial, ClearMark) {
		r.Errors = append(r.Errors, "Serial không hợp lệ")
	}
	m, okModel := models[strings.ToLower(in.Model)]
	switch {
	case in.Model == "":
		r.Errors = append(r.Errors, "Server mới: thiếu model")
	case !okModel:
		r.Errors = append(r.Errors, fmt.Sprintf("Model %q không có trong danh mục (xem sheet Danh mục)", in.Model))
	}
	var rack rackRef
	var okRack bool
	if in.Room == "" || in.Rack == "" || in.U == "" {
		r.Errors = append(r.Errors, "Server mới: cần đủ DC/Hall, Rack và U bắt đầu")
	} else if rack, okRack = racks[strings.ToLower(in.Room+"."+in.Rack)]; !okRack {
		r.Errors = append(r.Errors, fmt.Sprintf("Rack %s.%s không tồn tại", in.Room, in.Rack))
	}
	u, errU := strconv.Atoi(in.U)
	if in.U != "" && (errU != nil || u < 1) {
		r.Errors = append(r.Errors, fmt.Sprintf("U bắt đầu phải là số nguyên ≥ 1, đang là %q", in.U))
	}
	if okModel && okRack && errU == nil && u >= 1 {
		end := u + max(m.uHeight, 1) - 1
		if end > rack.uCount {
			r.Errors = append(r.Errors, fmt.Sprintf("%s: U%d–U%d vượt quá %dU của rack", rack.label, u, end, rack.uCount))
		}
		for _, it := range *units {
			if it.RackID != rack.id {
				continue
			}
			itEnd := it.UStart + max(it.UHeight, 1) - 1
			if u <= itEnd && it.UStart <= end {
				r.Errors = append(r.Errors, fmt.Sprintf("%s: U%d–U%d chồng lên %s (U%d–U%d)", rack.label, u, end, it.Label, it.UStart, itEnd))
			}
		}
	}
	if len(r.Errors) > 0 {
		im.add(*r)
		return nil
	}

	group, _ := textField(in.Group, "")
	fn, _ := textField(in.Function, "")
	note, _ := textField(in.Note, "")
	isTemp := strings.HasPrefix(strings.ToUpper(in.Serial), "TMP-")
	res, err := im.tx.ExecContext(im.ctx,
		`INSERT INTO servers(serial, serial_is_temp, group_name, function_name, note, model_id, rack_id, u_start) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Serial, isTemp, nullStr(group), nullStr(fn), nullStr(note), m.id, rack.id, u)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	loc := FormatLocation(strings.SplitN(rack.label, ".", 2)[0], strings.SplitN(rack.label, ".", 2)[1], u, m.uHeight)
	r.Changes = append(r.Changes, fmt.Sprintf("Model %s tại %s", m.name, loc))
	if group != "" {
		r.Changes = append(r.Changes, "Nhóm: "+group)
	}
	if fn != "" {
		r.Changes = append(r.Changes, "Function: "+fn)
	}
	*units = append(*units, UnitItem{Kind: "server", ID: id, Label: in.Serial, ModelID: m.id, RackID: rack.id,
		Rack: rack.label, UCount: rack.uCount, UStart: u, UHeight: m.uHeight})
	if err := im.record("server", id, "Thêm server"+im.suffix, nil,
		map[string]any{"serial": in.Serial, "model": m.name, "vị trí": loc, "nhóm": group, "function": fn, "ghi chú": note}); err != nil {
		return err
	}
	im.add(*r)
	return nil
}

// ---------- Range ----------

type rangeRef struct {
	id       int64
	prefix   netip.Prefix
	parentID sql.NullInt64
	vlanNo   int // 0 = không có VLAN
	kind     string
	zone     string
	link     string
	cluster  string
	gateway  string
	status   string
	purpose  string
	ticket   string
	note     string
	created  string // ngày tạo YYYY-MM-DD
	used     int
}

func (rf rangeRef) linkText() string {
	var c *string
	if rf.cluster != "" {
		c = &rf.cluster
	}
	return LinkText(rf.link, c)
}

func rangeByID(all []*rangeRef, id int64) *rangeRef {
	for _, rf := range all {
		if rf.id == id {
			return rf
		}
	}
	return nil
}

func hasChildRange(all []*rangeRef, id int64) bool {
	for _, rf := range all {
		if rf.parentID.Valid && rf.parentID.Int64 == id {
			return true
		}
	}
	return false
}

func parentText(all []*rangeRef, rf *rangeRef) string {
	if p := rangeByID(all, rf.parentID.Int64); p != nil {
		return p.prefix.String()
	}
	return "?"
}

// adoptees: range đã có nằm trong prefix mà dải mẹ hiện tại rộng hơn prefix (hoặc chưa có dải mẹ)
// → chuyển sang làm con của range mới (dải mẹ luôn là range nhỏ nhất chứa nó). selfID: bỏ qua chính range mới.
func adoptees(all []*rangeRef, prefix netip.Prefix, selfID int64) []*rangeRef {
	var out []*rangeRef
	for _, rf := range all {
		if rf.id == selfID || rf.prefix.Bits() <= prefix.Bits() || !prefix.Contains(rf.prefix.Addr()) {
			continue
		}
		if rf.parentID.Valid {
			if p := rangeByID(all, rf.parentID.Int64); p != nil && p.prefix.Bits() >= prefix.Bits() {
				continue // đã có dải mẹ nằm trong (hoặc bằng) range mới
			}
		}
		out = append(out, rf)
	}
	return out
}

// oneLevelErrors: cây range chỉ 1 cấp (quyết định 2026-12-29): range gốc → range con, range con không có con,
// Master Subnet ("Dải mẹ") chỉ ở cấp gốc. Chỉ kiểm phần dòng này đổi (range mới, đổi dải mẹ, đổi Gắn với).
func oneLevelErrors(all []*rangeRef, cur *rangeRef, next rangeRef, prefix netip.Prefix) []string {
	var errs []string
	hasParent := next.parentID.Valid
	parentChanged := cur == nil || cur.parentID != next.parentID
	if hasParent && parentChanged {
		if p := rangeByID(all, next.parentID.Int64); p != nil && p.parentID.Valid {
			errs = append(errs, fmt.Sprintf("Dải mẹ %s đã là dải con của %s: cây range chỉ 1 cấp", p.prefix, parentText(all, p)))
		}
		if cur != nil && hasChildRange(all, cur.id) {
			errs = append(errs, "Range đang có dải con nên không làm dải con của range khác: cây range chỉ 1 cấp")
		}
	}
	if cur == nil {
		for _, rf := range all {
			if rf.parentID.Valid && rf.prefix.Bits() < prefix.Bits() && rf.prefix.Contains(prefix.Addr()) &&
				!(hasParent && rf.id == next.parentID.Int64) { // dải mẹ đã chọn là dải con: đã báo ở trên
				errs = append(errs, fmt.Sprintf("%s nằm trong %s, mà %s đã là dải con của %s: cây range chỉ 1 cấp",
					prefix, rf.prefix, rf.prefix, parentText(all, rf)))
				break
			}
		}
		kids := adoptees(all, prefix, 0)
		if len(kids) > 0 && hasParent {
			errs = append(errs, fmt.Sprintf("%s chứa %s nên sẽ thành dải mẹ, nhưng lại nằm trong %s: cây range chỉ 1 cấp",
				prefix, kids[0].prefix, parentText(all, &next)))
		}
		for _, k := range kids {
			if hasChildRange(all, k.id) {
				errs = append(errs, fmt.Sprintf("%s chứa %s (đã có dải con): cây range chỉ 1 cấp", prefix, k.prefix))
				break
			}
		}
	}
	if next.link == "Parent" && hasParent && (parentChanged || cur.link != "Parent") {
		errs = append(errs, fmt.Sprintf("Gắn với %q chỉ dùng cho range cấp gốc: %s nằm trong %s (cây range chỉ 1 cấp)", LinkTextParent, prefix, parentText(all, &next)))
	}
	return errs
}

func (im *importer) loadRanges() ([]*rangeRef, error) {
	rows, err := im.tx.QueryContext(im.ctx, `
SELECT r.id, r.cidr, r.parent_id, coalesce(v.vlan_no, 0), r.kind, coalesce(z.name, ''), r.link, coalesce(cl.name, ''),
       coalesce(r.gateway, ''), coalesce(r.status, ''), coalesce(r.purpose, ''), coalesce(r.ticket, ''), coalesce(r.note, ''),
       (SELECT count(*) FROM ips i WHERE i.range_id = r.id), coalesce(r.created_on, '')
  FROM ip_ranges r
  LEFT JOIN zones z ON z.id = r.zone_id
  LEFT JOIN vlans v ON v.id = r.vlan_id
  LEFT JOIN switch_clusters cl ON cl.id = r.cluster_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*rangeRef
	for rows.Next() {
		var rf rangeRef
		var cidr string
		if err := rows.Scan(&rf.id, &cidr, &rf.parentID, &rf.vlanNo, &rf.kind, &rf.zone, &rf.link, &rf.cluster,
			&rf.gateway, &rf.status, &rf.purpose, &rf.ticket, &rf.note, &rf.used, &rf.created); err != nil {
			return nil, err
		}
		p, err := netip.ParsePrefix(cidr)
		if err != nil {
			continue // dữ liệu cũ lỗi: bỏ qua khi so khớp
		}
		rf.prefix = p.Masked()
		out = append(out, &rf)
	}
	return out, rows.Err()
}

func (im *importer) ranges(rows []ImportRange) error {
	if len(rows) == 0 {
		return nil
	}
	ctx, tx := im.ctx, im.tx
	all, err := im.loadRanges()
	if err != nil {
		return err
	}
	byPrefix := map[netip.Prefix]*rangeRef{}
	for _, rf := range all {
		byPrefix[rf.prefix] = rf
	}
	clusters := map[string]struct {
		id   int64
		name string
	}{}
	cr, err := tx.QueryContext(ctx, `SELECT id, name FROM switch_clusters`)
	if err != nil {
		return err
	}
	for cr.Next() {
		var id int64
		var n string
		if err := cr.Scan(&id, &n); err != nil {
			cr.Close()
			return err
		}
		clusters[strings.ToLower(n)] = struct {
			id   int64
			name string
		}{id, n}
	}
	if err := closeRows(cr); err != nil {
		return err
	}

	// Danh mục VLAN theo số: id, tên hiển thị, zone ("" nếu VLAN Public / Local không thuộc zone).
	type vlanRef struct {
		id         int64
		name, zone string
	}
	vlans := map[int]vlanRef{}
	vr, err := tx.QueryContext(ctx, `SELECT v.id, v.vlan_no, v.name, v.is_public, v.is_local, coalesce(z.name, ''), coalesce(z.is_dmz, 0), coalesce(v.label, '') FROM vlans v LEFT JOIN zones z ON z.id = v.zone_id`)
	if err != nil {
		return err
	}
	for vr.Next() {
		var ref vlanRef
		var no int
		var public, local, dmz bool
		var title, label string
		if err := vr.Scan(&ref.id, &no, &title, &public, &local, &ref.zone, &dmz, &label); err != nil {
			vr.Close()
			return err
		}
		ref.name = VLANName(no, title, VLANTag(public, local, dmz, label))
		vlans[no] = ref
	}
	if err := closeRows(vr); err != nil {
		return err
	}
	vlanID := func(no int) sql.NullInt64 {
		if v, ok := vlans[no]; ok && no != 0 {
			return sql.NullInt64{Int64: v.id, Valid: true}
		}
		return sql.NullInt64{}
	}
	vlanText := func(no int) string {
		if no == 0 {
			return ""
		}
		if v, ok := vlans[no]; ok {
			return v.name
		}
		return fmt.Sprint(no)
	}

	// Parse CIDR trước; xử lý range lớn trước để dải mẹ mới có trước dải con.
	type parsed struct {
		in     ImportRange
		prefix netip.Prefix
		err    string
	}
	items := make([]parsed, 0, len(rows))
	seen := map[netip.Prefix]int{}
	for _, in := range rows {
		it := parsed{in: in}
		if in.CIDR == "" {
			it.err = "Thiếu CIDR"
		} else if p, err := netip.ParsePrefix(in.CIDR); err != nil || !p.Addr().Is4() {
			it.err = fmt.Sprintf("CIDR không hợp lệ (chỉ hỗ trợ IPv4): %q", in.CIDR)
		} else {
			it.prefix = p.Masked()
			if first, dup := seen[it.prefix]; dup {
				it.err = fmt.Sprintf("CIDR trùng với dòng %d", first)
			} else {
				seen[it.prefix] = in.Row
			}
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(a, b int) bool {
		pa, pb := items[a].prefix, items[b].prefix
		if pa.IsValid() != pb.IsValid() {
			return !pa.IsValid()
		}
		return pa.IsValid() && pa.Bits() < pb.Bits()
	})

	for _, it := range items {
		in := it.in
		r := ImportRowResult{Sheet: "Range", Row: in.Row, Key: in.CIDR}
		if it.err != "" {
			r.Errors = append(r.Errors, it.err)
			im.add(r)
			continue
		}
		r.Key = it.prefix.String()
		cur := byPrefix[it.prefix]
		next := rangeRef{prefix: it.prefix}
		if cur != nil {
			next = *cur
		}

		// Loại.
		switch {
		case in.Kind == "":
			if cur == nil {
				r.Errors = append(r.Errors, "Range mới: thiếu Loại (Data/Mgmt)")
			}
		case strings.EqualFold(in.Kind, "Data"):
			next.kind = "Data"
		case strings.EqualFold(in.Kind, "Mgmt"):
			next.kind = "Mgmt"
		default:
			r.Errors = append(r.Errors, fmt.Sprintf("Loại phải là Data hoặc Mgmt, đang là %q", in.Kind))
		}

		// Gắn với.
		var clusterID int64
		switch {
		case in.Link == "":
			if cur == nil {
				r.Errors = append(r.Errors, "Range mới: thiếu cột Gắn với")
			}
		case strings.EqualFold(in.Link, LinkTextUnlinked):
			next.link, next.cluster = "Unlinked", ""
		case strings.EqualFold(in.Link, LinkTextAnycast):
			next.link, next.cluster = "Anycast", ""
		case strings.EqualFold(in.Link, LinkTextParent):
			next.link, next.cluster = "Parent", ""
		default:
			c, ok := clusters[strings.ToLower(in.Link)]
			if !ok {
				r.Errors = append(r.Errors, fmt.Sprintf("Gắn với %q: không phải cụm switch nào, cũng không phải %q/%q/%q",
					in.Link, LinkTextUnlinked, LinkTextAnycast, LinkTextParent))
			} else {
				next.link, next.cluster = "Cluster", c.name
			}
		}
		if next.cluster != "" {
			clusterID = clusters[strings.ToLower(next.cluster)].id
		}

		// Trạng thái.
		if in.Status == ClearMark {
			next.status = ""
		} else if in.Status != "" {
			ok := false
			for _, s := range RangeStatuses {
				if strings.EqualFold(in.Status, s) {
					next.status, ok = s, true
				}
			}
			if !ok {
				r.Errors = append(r.Errors, fmt.Sprintf("Trạng thái %q không hợp lệ (%s)", in.Status, strings.Join(RangeStatuses, ", ")))
			}
		}

		// Gateway.
		if in.Gateway == ClearMark {
			next.gateway = ""
		} else if in.Gateway != "" {
			// Nhiều gateway: cách nhau bởi dấu phẩy. Gateway không được là network / broadcast (trừ Anycast).
			gws, err := ParseGateways(in.Gateway)
			if err != nil {
				r.Errors = append(r.Errors, fmt.Sprintf("Gateway không hợp lệ: %q", in.Gateway))
			} else {
				pr := IPRange{Prefix: it.prefix, Anycast: next.link == "Anycast"}
				ok := true
				for _, a := range gws {
					switch {
					case !it.prefix.Contains(a):
						r.Errors = append(r.Errors, fmt.Sprintf("Gateway %s nằm ngoài %s", a, it.prefix))
						ok = false
					case !pr.Anycast && (a == pr.Network() || a == pr.Broadcast()):
						r.Errors = append(r.Errors, fmt.Sprintf("Gateway %s là địa chỉ network/broadcast của %s", a, it.prefix))
						ok = false
					}
				}
				if ok {
					next.gateway = FormatGateways(gws)
				}
			}
		}
		// Anycast (không giữ chỗ) và Master Subnet không cấp IP nên không có gateway: chặn gateway mới / đổi gateway.
		// Gateway cũ đang lưu (dữ liệu cũ, hoặc đổi Gắn với giữ nguyên gateway) được giữ nhưng bỏ qua.
		if (next.link == "Anycast" || next.link == "Parent") && next.gateway != "" {
			old := ""
			if cur != nil {
				old = cur.gateway
				if gws, err := ParseGateways(old); err == nil {
					old = FormatGateways(gws) // dữ liệu cũ có thể chưa chuẩn hóa ("a,b")
				}
			}
			if next.gateway != old {
				kind := "Subnet Anycast"
				if next.link == "Parent" {
					kind = "Master Subnet"
				}
				r.Errors = append(r.Errors, fmt.Sprintf("%s không có gateway: bỏ trống Gateway", kind))
			}
		}

		// Dải mẹ: ghi rõ thì phải chứa range này; để trống với range mới thì tự chọn range nhỏ nhất chứa nó.
		var parent *rangeRef
		switch {
		case in.Parent == ClearMark:
			next.parentID = sql.NullInt64{}
		case in.Parent != "":
			pp, err := netip.ParsePrefix(in.Parent)
			if err != nil || !pp.Addr().Is4() {
				r.Errors = append(r.Errors, fmt.Sprintf("Dải mẹ không hợp lệ: %q", in.Parent))
				break
			}
			parent = byPrefix[pp.Masked()]
			switch {
			case parent == nil:
				r.Errors = append(r.Errors, fmt.Sprintf("Dải mẹ %s chưa có (thêm dòng cho dải mẹ hoặc tạo trước)", pp.Masked()))
			case parent.prefix.Bits() >= it.prefix.Bits() || !parent.prefix.Contains(it.prefix.Addr()):
				r.Errors = append(r.Errors, fmt.Sprintf("Dải mẹ %s không chứa %s", parent.prefix, it.prefix))
			default:
				next.parentID = sql.NullInt64{Int64: parent.id, Valid: true}
			}
		case cur == nil:
			for _, rf := range all {
				if rf.prefix.Bits() < it.prefix.Bits() && rf.prefix.Contains(it.prefix.Addr()) &&
					(parent == nil || rf.prefix.Bits() > parent.prefix.Bits()) {
					parent = rf
				}
			}
			if parent != nil {
				next.parentID = sql.NullInt64{Int64: parent.id, Valid: true}
			}
		}
		r.Errors = append(r.Errors, oneLevelErrors(all, cur, next, it.prefix)...)

		next.purpose, _ = textField(in.Purpose, next.purpose)
		next.ticket, _ = textField(in.Ticket, next.ticket)
		switch c := strings.TrimSpace(in.CreatedOn); {
		case c == ClearMark:
			next.created = ""
		case c != "":
			if d, ok := ParseDate(c); ok {
				next.created = d
			} else {
				r.Errors = append(r.Errors, fmt.Sprintf("Ngày tạo không hợp lệ: %q (YYYY-MM-DD hoặc DD/MM/YYYY)", c))
			}
		case cur == nil:
			next.created = Today()
		}
		next.note, _ = textField(in.Note, next.note)
		if in.Zone == ClearMark {
			next.zone = ""
		} else if in.Zone != "" {
			if IsReservedZoneName(in.Zone) {
				r.Errors = append(r.Errors, "Không có zone \"Public\": Public là thuộc tính của VLAN (chọn VLAN Public ở cột VLAN, bỏ trống cột Zone)")
			} else {
				next.zone = in.Zone
			}
		}
		switch {
		case in.VLAN == ClearMark:
			next.vlanNo = 0
		case in.VLAN != "":
			if n, ok := ParseVLANNo(in.VLAN); ok {
				next.vlanNo = n
			} else {
				r.Errors = append(r.Errors, fmt.Sprintf("VLAN %q không hợp lệ: ghi số 1–4094, ví dụ 200 hoặc 200(Tên)", in.VLAN))
			}
		}

		// VLAN / Zone (quyết định 2026-12-03): Anycast không VLAN, không zone; subnet gắn cụm / chưa gắn bắt buộc có VLAN;
		// có VLAN thì zone lấy theo VLAN. Dữ liệu cũ chỉ bị kiểm khi dòng này ĐỔI Gắn với / VLAN / Zone
		// (xuất template rồi nhập lại không bị chặn vì subnet cũ chưa có VLAN).
		// Đổi Loại cũng tính (Mgmt → Data phải có VLAN).
		touched := cur == nil || next.link != cur.link || next.cluster != cur.cluster || next.vlanNo != cur.vlanNo ||
			!strings.EqualFold(next.zone, cur.zone) || next.kind != cur.kind
		if touched {
			switch next.link {
			case "Anycast":
				if in.VLAN != "" && in.VLAN != ClearMark || in.Zone != "" && in.Zone != ClearMark {
					r.Errors = append(r.Errors, "Subnet Anycast không có VLAN và zone: bỏ trống VLAN, Zone")
				}
				next.vlanNo, next.zone = 0, ""
			case "Cluster", "Unlinked":
				// Subnet MGMT không bắt buộc VLAN / zone (quyết định 2026-12-04).
				if next.vlanNo == 0 && next.kind != "Mgmt" {
					msg := "Chọn VLAN cho subnet Data (chỉ Anycast, Master Subnet và subnet MGMT không cần VLAN)"
					if cur != nil && cur.vlanNo != 0 {
						// Bỏ VLAN của subnet đang gắn cụm / chưa gắn: thường là muốn biến nó thành Master Subnet.
						msg = fmt.Sprintf("Subnet vẫn gắn với %s nên phải có VLAN. Muốn chia subnet con: đổi \"Gắn với\" thành Master Subnet, "+
							"hoặc giữ VLAN và dùng nút \"+ Subnet con\"", next.linkText())
					}
					r.Errors = append(r.Errors, msg)
				}
			}
			if next.vlanNo != 0 {
				v, ok := vlans[next.vlanNo]
				switch {
				case !ok:
					r.Errors = append(r.Errors, fmt.Sprintf("VLAN %d chưa có: tạo ở tab VLAN trước", next.vlanNo))
				case in.Zone != "" && in.Zone != ClearMark && !strings.EqualFold(in.Zone, v.zone):
					r.Errors = append(r.Errors, fmt.Sprintf("Zone lấy theo VLAN: %s (bỏ trống cột Zone)", v.name))
				default:
					next.zone = v.zone
				}
			} else if next.link == "Cluster" || next.link == "Unlinked" {
				// Không VLAN (subnet MGMT): không có zone. Chỉ Master Subnet không VLAN mới đặt zone riêng.
				// Gõ zone mới → lỗi; zone cũ (của VLAN vừa bỏ / dữ liệu cũ) → bỏ theo.
				curZone := ""
				if cur != nil {
					curZone = cur.zone
				}
				if in.Zone != "" && in.Zone != ClearMark && !strings.EqualFold(in.Zone, curZone) {
					r.Errors = append(r.Errors, "Subnet không có VLAN thì không có zone (zone lấy theo VLAN; chỉ Master Subnet đặt zone riêng): bỏ trống cột Zone hoặc chọn VLAN")
				}
				next.zone = ""
			}
		}

		// Quy tắc với range đang có IP: không đổi loại, không đổi cách gắn; gateway không trùng IP đã cấp.
		if cur != nil && cur.used > 0 {
			if next.kind != cur.kind {
				r.Errors = append(r.Errors, fmt.Sprintf("Range đang có %d IP: không đổi loại %s → %s", cur.used, cur.kind, next.kind))
			}
			if next.link != cur.link || next.cluster != cur.cluster {
				r.Errors = append(r.Errors, fmt.Sprintf("Range đang có %d IP: không đổi Gắn với %s → %s", cur.used, cur.linkText(), next.linkText()))
			}
			if next.gateway != "" && next.gateway != cur.gateway && next.link != "Anycast" {
				gws, _ := ParseGateways(next.gateway)
				for _, g := range gws {
					if holder := addrHolder(ctx, tx, g.String()); holder != "" {
						r.Errors = append(r.Errors, fmt.Sprintf("Gateway %s đang được cấp %s", g, holder))
					}
				}
			}
		}
		if len(r.Errors) > 0 {
			im.add(r)
			continue
		}

		// Zone: tạo mới nếu chưa có.
		var zoneID sql.NullInt64
		if next.zone != "" {
			var zid int64
			var zname string
			err := tx.QueryRowContext(ctx, `SELECT id, name FROM zones WHERE lower(name) = lower(?)`, next.zone).Scan(&zid, &zname)
			if errors.Is(err, sql.ErrNoRows) {
				res, err := tx.ExecContext(ctx, `INSERT INTO zones(name, is_dmz) VALUES (?, 1)`, next.zone) // zone mới mặc định DMZ
				if err != nil {
					return err
				}
				if zid, err = res.LastInsertId(); err != nil {
					return err
				}
				zname = next.zone
				im.res.ZonesNew = append(im.res.ZonesNew, zname)
				if err := im.record("zone", zid, "Thêm zone"+im.suffix, nil, map[string]any{"tên": zname}); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			next.zone = zname
			zoneID = sql.NullInt64{Int64: zid, Valid: true}
		}

		cluster := sql.NullInt64{Int64: clusterID, Valid: next.link == "Cluster"}
		parentCIDR := func(id sql.NullInt64) string {
			if !id.Valid {
				return ""
			}
			for _, rf := range all {
				if rf.id == id.Int64 {
					return rf.prefix.String()
				}
			}
			return "?"
		}

		if cur == nil {
			res, err := tx.ExecContext(ctx, `
INSERT INTO ip_ranges(cidr, parent_id, vlan_id, kind, zone_id, link, cluster_id, gateway, status, purpose, ticket, note, created_on)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				it.prefix.String(), next.parentID, vlanID(next.vlanNo), next.kind, zoneID, next.link, cluster,
				nullStr(next.gateway), nullStr(next.status), nullStr(next.purpose), nullStr(next.ticket), nullStr(next.note), nullStr(next.created))
			if err != nil {
				return err
			}
			if next.id, err = res.LastInsertId(); err != nil {
				return err
			}
			n := next
			all = append(all, &n)
			byPrefix[it.prefix] = &n
			r.Action = ImportCreate
			r.Changes = append(r.Changes, fmt.Sprintf("%s, gắn với %s", next.kind, next.linkText()))
			if p := parentCIDR(next.parentID); p != "" {
				r.Changes = append(r.Changes, "Dải mẹ: "+p)
			}
			if err := im.record("range", next.id, "Thêm range"+im.suffix, nil, map[string]any{
				"cidr": it.prefix.String(), "loại": next.kind, "gắn với": next.linkText(), "dải mẹ": parentCIDR(next.parentID),
				"vlan": vlanText(next.vlanNo), "zone": next.zone, "gateway": next.gateway, "trạng thái": next.status,
			}); err != nil {
				return err
			}
			// Range đã có nằm trong range mới mà dải mẹ hiện tại rộng hơn range mới (hoặc chưa có dải mẹ)
			// → chuyển sang làm con của range mới (dải mẹ luôn là range nhỏ nhất chứa nó).
			var adopted []string
			for _, rf := range adoptees(all, it.prefix, n.id) {
				old := parentCIDR(rf.parentID)
				if _, err := tx.ExecContext(ctx, `UPDATE ip_ranges SET parent_id = ? WHERE id = ?`, n.id, rf.id); err != nil {
					return err
				}
				rf.parentID = sql.NullInt64{Int64: n.id, Valid: true}
				if err := im.record("range", rf.id, "Sửa range"+im.suffix,
					map[string]any{"dải mẹ": old}, map[string]any{"dải mẹ": it.prefix.String()}); err != nil {
					return err
				}
				adopted = append(adopted, rf.prefix.String())
			}
			if len(adopted) > 0 {
				r.Changes = append(r.Changes, "Nhận làm con: "+strings.Join(adopted, ", "))
			}
			im.add(r)
			continue
		}

		oldV, newV := map[string]any{}, map[string]any{}
		diff := func(label string, a, b string) {
			if a != b {
				r.Changes = append(r.Changes, change(label, a, b))
				oldV[strings.ToLower(label)], newV[strings.ToLower(label)] = a, b
			}
		}
		diff("Dải mẹ", parentCIDR(cur.parentID), parentCIDR(next.parentID))
		diff("VLAN", vlanText(cur.vlanNo), vlanText(next.vlanNo))
		diff("Loại", cur.kind, next.kind)
		diff("Zone", cur.zone, next.zone)
		diff("Gắn với", cur.linkText(), next.linkText())
		diff("Gateway", cur.gateway, next.gateway)
		diff("Trạng thái", cur.status, next.status)
		diff("Mục đích", cur.purpose, next.purpose)
		diff("Mã ticket", cur.ticket, next.ticket)
		diff("Ngày tạo", cur.created, next.created)
		diff("Ghi chú", cur.note, next.note)
		if len(r.Changes) == 0 {
			r.Action = ImportUnchanged
			im.add(r)
			continue
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE ip_ranges SET parent_id = ?, vlan_id = ?, kind = ?, zone_id = ?, link = ?, cluster_id = ?, gateway = ?,
       status = ?, purpose = ?, ticket = ?, note = ?, created_on = ?
 WHERE id = ?`,
			next.parentID, vlanID(next.vlanNo), next.kind, zoneID, next.link, cluster, nullStr(next.gateway),
			nullStr(next.status), nullStr(next.purpose), nullStr(next.ticket), nullStr(next.note), nullStr(next.created), cur.id); err != nil {
			return err
		}
		if err := im.record("range", cur.id, "Sửa range"+im.suffix, oldV, newV); err != nil {
			return err
		}
		*cur = next
		r.Action = ImportUpdate
		im.add(r)
	}
	return nil
}

// ---------- Danh mục cho template ----------

// TemplateCatalog là các giá trị hợp lệ để điền template (dropdown + sheet Danh mục).
type TemplateCatalog struct {
	Models   []string // tên model server
	Rooms    []string // mã DC/Hall
	Racks    []string // "L03_01.F12 (42U)"
	Clusters []string // tên cụm switch
	Zones    []string
	// Cho các sheet mới.
	Sites        []string
	SwitchModels []string
	Switches     []string
	PortTypes    []string // loại port khai báo ở model switch
}

// LoadTemplateCatalog đọc danh mục, mỗi danh sách xếp theo tên.
func LoadTemplateCatalog(ctx context.Context, q Querier) (TemplateCatalog, error) {
	var c TemplateCatalog
	list := func(query string) ([]string, error) {
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, rows.Err()
	}
	var err error
	if c.Models, err = list(`SELECT name FROM server_models ORDER BY lower(name)`); err != nil {
		return c, err
	}
	if c.Rooms, err = list(`SELECT code FROM rooms ORDER BY code`); err != nil {
		return c, err
	}
	if c.Racks, err = list(`SELECT rm.code || '.' || r.code || ' (' || r.u_count || 'U)' FROM racks r JOIN rooms rm ON rm.id = r.room_id ORDER BY rm.code, length(r.code), r.code`); err != nil {
		return c, err
	}
	if c.Clusters, err = list(`SELECT name FROM switch_clusters ORDER BY name`); err != nil {
		return c, err
	}
	if c.Zones, err = list(`SELECT name FROM zones ORDER BY name`); err != nil {
		return c, err
	}
	if c.Sites, err = list(`SELECT name FROM sites ORDER BY name`); err != nil {
		return c, err
	}
	if c.SwitchModels, err = list(`SELECT name FROM switch_models ORDER BY lower(name)`); err != nil {
		return c, err
	}
	if c.Switches, err = list(`SELECT name FROM switches ORDER BY lower(name)`); err != nil {
		return c, err
	}
	c.PortTypes, err = PortTypes(ctx, q)
	return c, err
}

// vi: tổng kết bằng tiếng Việt để ghi lịch sử.
func (s ImportSummary) vi() map[string]int {
	return map[string]int{"thêm": s.Created, "cập nhật": s.Updated, "không đổi": s.Unchanged}
}
