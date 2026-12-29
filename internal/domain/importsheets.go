package domain

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Các sheet nhập liệu ngoài Server / Range (quyết định 2026-12-09): vị trí, rack, zone, VLAN, cụm switch,
// model, switch, lỗ switch, đấu nối, IP. Cùng quy ước ô với Server / Range (ô trống = giữ nguyên, "-" = xóa),
// mỗi dòng thêm mới hoặc cập nhật theo khóa; KHÔNG xóa đối tượng qua import. Mỗi dòng gọi đúng hàm ghi của
// màn hình tương ứng (cùng quy tắc, cùng lịch sử) trong một SAVEPOINT: dòng lỗi được hoàn tác, còn dòng lỗi
// thì không lưu gì.

// Tên sheet (Excel không cho "/" trong tên sheet nên DC/Hall ghi là DC-Hall).
const (
	SheetServer      = "Server"
	SheetRange       = "Range"
	SheetSite        = "Site"
	SheetBuilding    = "Building"
	SheetRoom        = "DC-Hall"
	SheetRack        = "Rack"
	SheetZone        = "Zone"
	SheetVLAN        = "VLAN"
	SheetCluster     = "Cụm switch"
	SheetSwitchModel = "Model switch"
	SheetServerModel = "Model server"
	SheetModelPort   = "Port model server"
	SheetSwitch      = "Switch"
	SheetSwitchPort  = "Lỗ switch"
	SheetCable       = "Đấu nối"
	SheetIP          = "IP"
)

// SheetOrder là thứ tự xử lý (và thứ tự hiện kết quả): đối tượng được tham chiếu đi trước.
var SheetOrder = []string{
	SheetSite, SheetBuilding, SheetRoom, SheetRack, SheetZone, SheetVLAN, SheetCluster,
	SheetSwitchModel, SheetServerModel, SheetModelPort, SheetSwitch, SheetSwitchPort,
	SheetRange, SheetServer, SheetCable, SheetIP,
}

// Tiêu đề cột của các sheet mới.
const (
	hName       = "Tên"
	hVoltage    = "Điện áp (V)"
	hSite       = "Site"
	hBuilding   = "Building"
	hAddress    = "Địa chỉ"
	hDesc       = "Mô tả"
	hCode       = "Mã"
	hKind       = "Loại"
	hRoom       = "DC/Hall"
	hRack       = "Rack"
	hUCount     = "Số U"
	hLimit      = "Ngưỡng (W)"
	hDMZ        = "DMZ"
	hNote       = "Ghi chú"
	hVLAN       = "VLAN"
	hZone       = "Zone"
	hLabel      = "Nhãn"
	hPorts      = "Số port"
	hMembers    = "Số member"
	hPortType   = "Loại port"
	hPortRows   = "Số hàng port"
	hPSU        = "Số PSU"
	hPSUWatt    = "W mỗi PSU"
	hLoad       = "Hệ số tải (%)"
	hModel      = "Model"
	hPort       = "Port"
	hSpeed      = "Tốc độ"
	hSwitch     = "Switch"
	hMember     = "Member"
	hCluster    = "Cụm"
	hUStart     = "U bắt đầu"
	hHole       = "Lỗ"
	hUnusable   = "Không dùng"
	hReason     = "Lý do"
	hSerial     = "Serial"
	hServerPort = "Port server"
	hIP         = "IP"
	hSubnet     = "Subnet"
	hStatus     = "Trạng thái"
	hMAC        = "MAC"
	hOwner      = "Người phụ trách"
	hHostname   = "Hostname"
)

// Tiêu đề cột ở sheet Danh mục dùng làm danh sách thả xuống (sheet Danh mục do gói xlsx dựng).
const (
	CatSite          = "Site"
	CatRoom          = "DC/Hall"
	CatServerModel   = "Model server"
	CatSwitchModel   = "Model switch"
	CatCluster       = "Cụm switch"
	CatSwitch        = "Switch"
	CatZone          = "Zone"
	CatYesNo         = "Có/Không"
	CatRoomKind      = "Loại DC/Hall"
	CatVLANKind      = "Loại VLAN"
	CatPortKind      = "Loại port server"
	CatPortType      = "Loại port (switch)"
	CatIPStatus      = "Trạng thái IP"
	CatRangeKind     = "Loại (range)"
	CatRangeLink     = "Gắn với (range)"
	CatRangeStatus   = "Trạng thái (range)"
	CatRackWithUnits = "Rack (số U)"
)

// Giá trị ô Có/Không.
const (
	cellYes = "Có"
	cellNo  = "Không"
)

// Loại VLAN trong sheet VLAN.
const (
	vlanKindPublic = "Public"
	vlanKindLocal  = "Local"
	vlanKindZone   = "Zone"
)

// SheetColumn là một cột của sheet nhập liệu.
type SheetColumn struct {
	Header   string
	Width    float64
	Required bool   // bắt buộc khi thêm mới (tô đậm)
	Text     bool   // định dạng ô chữ (giữ số 0 đầu, không đổi thành số)
	Note     string // chú thích ở ô tiêu đề
	Drop     string // tiêu đề cột ở sheet Danh mục làm danh sách thả xuống
}

// SheetSpec mô tả một sheet nhập liệu mới.
type SheetSpec struct {
	Name    string
	Admin   bool   // cần quyền Quản trị (còn lại: Vận hành)
	Guide   string // một dòng cho sheet Hướng dẫn
	Columns []SheetColumn
}

// ExtraSheets là các sheet ngoài Server / Range, theo thứ tự trong file Excel.
var ExtraSheets = []SheetSpec{
	{Name: SheetSite, Admin: true, Guide: "Site: khớp theo Tên. Điện áp trống = 230 V.", Columns: []SheetColumn{
		{Header: hName, Width: 24, Required: true, Text: true},
		{Header: hVoltage, Width: 12, Note: "Trống khi thêm mới = 230"},
	}},
	{Name: SheetBuilding, Admin: true, Guide: "Building: khớp theo Site + Tên.", Columns: []SheetColumn{
		{Header: hSite, Width: 20, Required: true, Text: true, Drop: CatSite},
		{Header: hName, Width: 20, Required: true, Text: true},
		{Header: hAddress, Width: 40},
		{Header: hDesc, Width: 24},
	}},
	{Name: SheetRoom, Admin: true, Guide: "DC-Hall: khớp theo Mã. Ghi Site + Building để chuyển DC/Hall sang building khác.", Columns: []SheetColumn{
		{Header: hCode, Width: 14, Required: true, Text: true, Note: "Ví dụ L03_01"},
		{Header: hKind, Width: 8, Required: true, Drop: CatRoomKind, Note: "DC hoặc Hall"},
		{Header: hSite, Width: 20, Required: true, Text: true, Drop: CatSite},
		{Header: hBuilding, Width: 20, Required: true, Text: true},
	}},
	{Name: SheetRack, Admin: true, Guide: "Rack: khớp theo DC/Hall + Rack.", Columns: []SheetColumn{
		{Header: hRoom, Width: 12, Required: true, Text: true, Drop: CatRoom},
		{Header: hRack, Width: 10, Required: true, Text: true, Note: "Ví dụ F12"},
		{Header: hUCount, Width: 8, Note: fmt.Sprintf("Trống khi thêm mới = %d", DefaultRackU)},
		{Header: hLimit, Width: 12, Note: fmt.Sprintf("Ngưỡng công suất. Trống khi thêm mới = %d", int(DefaultRackLimitW))},
	}},
	{Name: SheetZone, Admin: false, Guide: "Zone: khớp theo Tên. DMZ trống khi thêm mới = Có.", Columns: []SheetColumn{
		{Header: hName, Width: 20, Required: true, Text: true},
		{Header: hDMZ, Width: 8, Drop: CatYesNo, Note: "Có / Không. Trống khi thêm mới = Có"},
		{Header: hNote, Width: 30},
	}},
	{Name: SheetVLAN, Admin: false, Guide: "VLAN: khớp theo số VLAN. Loại Zone cần cột Zone; Public / Local được ghi Zone (Public không dùng zone DMZ).", Columns: []SheetColumn{
		{Header: hVLAN, Width: 10, Required: true, Text: true, Note: "Số 1–4094, ví dụ 200"},
		{Header: hName, Width: 20, Text: true, Note: "Tên VLAN (bắt buộc khi thêm mới), hiển thị dạng 200(Tên)"},
		{Header: hKind, Width: 10, Required: true, Drop: CatVLANKind, Note: "Public / Local / Zone"},
		{Header: hZone, Width: 16, Drop: CatZone, Note: "Bắt buộc khi Loại = Zone; tùy chọn khi Public / Local (Public không dùng zone DMZ); - = bỏ zone"},
		{Header: hLabel, Width: 16, Note: "Nhãn tự đặt (bỏ qua khi Public / Local / zone DMZ)"},
		{Header: hNote, Width: 30},
	}},
	{Name: SheetCluster, Admin: true, Guide: "Cụm switch: khớp theo Tên. Vị trí ghi cấp thấp nhất cần (Site; Site + Building; hoặc DC/Hall).", Columns: []SheetColumn{
		{Header: hName, Width: 14, Required: true, Text: true},
		{Header: hSite, Width: 18, Text: true, Drop: CatSite},
		{Header: hBuilding, Width: 18, Text: true},
		{Header: hRoom, Width: 12, Text: true, Drop: CatRoom},
		{Header: hNote, Width: 30},
	}},
	{Name: SheetSwitchModel, Admin: true, Guide: "Model switch: khớp theo Tên. Số member chỉ dùng khi thêm mới.", Columns: []SheetColumn{
		{Header: hName, Width: 20, Required: true, Text: true},
		{Header: hPorts, Width: 9, Required: true, Note: "Số port mỗi member"},
		{Header: hMembers, Width: 10, Required: true, Note: "Chỉ dùng khi thêm mới"},
		{Header: hUCount, Width: 8, Required: true, Note: "Số U mỗi member"},
		{Header: hPortType, Width: 14, Note: "Ví dụ SFP28, RJ45"},
		{Header: hPortRows, Width: 12, Note: "Số hàng port khi vẽ mặt switch. Trống khi thêm mới = 2"},
	}},
	{Name: SheetServerModel, Admin: true, Guide: "Model server: khớp theo Tên. Sửa model áp dụng cho mọi server dùng model (quy tắc 8).", Columns: []SheetColumn{
		{Header: hName, Width: 20, Required: true, Text: true},
		{Header: hDesc, Width: 24},
		{Header: hUCount, Width: 8, Required: true},
		{Header: hPSU, Width: 8},
		{Header: hPSUWatt, Width: 10},
		{Header: hLoad, Width: 13, Note: "Phần trăm 0–100, ví dụ 35"},
	}},
	{Name: SheetModelPort, Admin: true, Guide: "Port model server: khớp theo Model + Port. Chỉ thêm / sửa port; xóa port làm trên web.", Columns: []SheetColumn{
		{Header: hModel, Width: 20, Required: true, Text: true, Drop: CatServerModel},
		{Header: hPort, Width: 12, Required: true, Text: true, Note: "Ví dụ port0, mgmt"},
		{Header: hKind, Width: 8, Required: true, Drop: CatPortKind, Note: "Data hoặc Mgmt (tối đa 1 Mgmt)"},
		{Header: hSpeed, Width: 8, Required: true, Text: true, Note: "Ví dụ 1G, 10G, 25G"},
		{Header: hPortType, Width: 14, Drop: CatPortType, Note: "Loại port đã khai báo ở model switch"},
	}},
	{Name: SheetSwitch, Admin: true, Guide: "Switch: mỗi dòng một member, khớp theo Tên + Member. Switch mới cần đủ dòng cho mọi member của model.", Columns: []SheetColumn{
		{Header: hName, Width: 18, Required: true, Text: true, Note: "Chưa có tên thật: TMP-..."},
		{Header: hMember, Width: 8, Note: "0, 1, … Trống = 0"},
		{Header: hCluster, Width: 10, Text: true, Drop: CatCluster, Note: "\"-\" = bỏ khỏi cụm"},
		{Header: hModel, Width: 16, Required: true, Text: true, Drop: CatSwitchModel},
		{Header: hRoom, Width: 12, Required: true, Text: true, Drop: CatRoom},
		{Header: hRack, Width: 10, Required: true, Text: true},
		{Header: hUStart, Width: 10, Required: true},
	}},
	{Name: SheetSwitchPort, Admin: true, Guide: "Lỗ switch: đặt / bỏ \"Không dùng\" (chỉ lỗ trống). File kèm dữ liệu chỉ liệt kê lỗ đang Không dùng.", Columns: []SheetColumn{
		{Header: hSwitch, Width: 18, Required: true, Text: true, Drop: CatSwitch},
		{Header: hHole, Width: 12, Required: true, Text: true, Note: "Ví dụ 0/0/12 (có thể ghi xe-0/0/12)"},
		{Header: hUnusable, Width: 11, Required: true, Drop: CatYesNo, Note: "Có / Không"},
		{Header: hReason, Width: 30},
	}},
	{Name: SheetCable, Admin: false, Guide: "Đấu nối: khớp theo Serial + Port server. Switch + Lỗ khác hiện tại = chuyển dây; \"-\" = rút dây (IP giữ lại, gắn cờ).", Columns: []SheetColumn{
		{Header: hSerial, Width: 24, Required: true, Text: true},
		{Header: hServerPort, Width: 12, Required: true, Text: true, Note: "Tên port theo model, ví dụ port0, mgmt"},
		{Header: hSwitch, Width: 18, Text: true, Drop: CatSwitch},
		{Header: hHole, Width: 12, Text: true, Note: "Ví dụ 0/0/12 (có thể ghi et-0/0/12). \"-\" = rút dây"},
	}},
	{Name: SheetIP, Admin: false, Guide: "IP: khớp theo IP. Có Serial = cấp cho server (quy tắc 1, 2); không Serial = IP không gắn server. Không đổi server của IP qua import.", Columns: []SheetColumn{
		{Header: hIP, Width: 15, Required: true, Text: true},
		{Header: hSubnet, Width: 18, Text: true, Note: "Trống: tự chọn subnet nhỏ nhất chứa IP"},
		{Header: hSerial, Width: 24, Text: true},
		{Header: hStatus, Width: 10, Drop: CatIPStatus, Note: "Used / Reserved / DHCP / Offline"},
		{Header: hMAC, Width: 18, Text: true},
		{Header: hOwner, Width: 18},
		{Header: hHostname, Width: 22, Text: true},
		{Header: hNote, Width: 30},
	}},
}

// SheetSpecByName trả về đặc tả sheet mới theo tên (không phân biệt hoa thường).
func SheetSpecByName(name string) (SheetSpec, bool) {
	for _, s := range ExtraSheets {
		if strings.EqualFold(strings.TrimSpace(name), s.Name) {
			return s, true
		}
	}
	return SheetSpec{}, false
}

// SheetRow là một dòng của sheet mới: tiêu đề cột → giá trị đã trim.
type SheetRow struct {
	Row   int               `json:"row"`
	Cells map[string]string `json:"cells"`
}

func (r SheetRow) get(h string) string { return strings.TrimSpace(r.Cells[h]) }

// SheetSummary là tổng kết một sheet.
type SheetSummary struct {
	Sheet string `json:"sheet"`
	ImportSummary
}

// AdminSheetsWithRows trả về các sheet có dữ liệu cần quyền Quản trị.
func (d ImportData) AdminSheetsWithRows() []string {
	var out []string
	if len(d.Ranges) > 0 {
		out = append(out, SheetRange)
	}
	for _, s := range ExtraSheets {
		if s.Admin && len(d.Sheets[s.Name]) > 0 {
			out = append(out, s.Name)
		}
	}
	return out
}

func (d ImportData) rowCount() (total, most int) {
	for _, n := range []int{len(d.Servers), len(d.Ranges)} {
		total += n
		most = max(most, n)
	}
	for _, rows := range d.Sheets {
		total += len(rows)
		most = max(most, len(rows))
	}
	return total, most
}

func sheetIndex(name string) int {
	for i, s := range SheetOrder {
		if s == name {
			return i
		}
	}
	return len(SheetOrder)
}

// ---------- Khung xử lý một dòng ----------

// try chạy fn trong SAVEPOINT: lỗi quy tắc → hoàn tác phần fn đã ghi, trả lời báo; lỗi khác → trả lỗi.
func (im *importer) try(fn func() error) (string, error) {
	if _, err := im.tx.ExecContext(im.ctx, `SAVEPOINT import_row`); err != nil {
		return "", err
	}
	err := fn()
	var re *RuleError
	switch {
	case err == nil:
		_, err = im.tx.ExecContext(im.ctx, `RELEASE import_row`)
		return "", err
	case errors.As(err, &re):
		if _, e := im.tx.ExecContext(im.ctx, `ROLLBACK TO import_row`); e != nil {
			return "", e
		}
		if _, e := im.tx.ExecContext(im.ctx, `RELEASE import_row`); e != nil {
			return "", e
		}
		return re.Msg, nil
	}
	return "", err
}

// apply chạy fn bằng try; thành công → r.Action = action, lỗi quy tắc → thêm vào r.Errors.
func (im *importer) apply(r *ImportRowResult, action string, fn func() error) error {
	msg, err := im.try(fn)
	if err != nil {
		return err
	}
	if msg != "" {
		r.Errors = append(r.Errors, msg)
		r.Changes = nil
		return nil
	}
	r.Action = action
	return nil
}

// keyedRows lặp các dòng: kiểm khóa (key trả về khóa hiển thị, khóa so trùng, lỗi), báo trùng khóa trong file,
// rồi gọi fn cho dòng hợp lệ. fn điền kết quả vào r; dòng nào cũng được ghi nhận qua im.add.
func (im *importer) keyedRows(sheet string, rows []SheetRow, key func(SheetRow) (string, string, string),
	fn func(in SheetRow, r *ImportRowResult) error) error {
	seen := map[string]int{}
	for _, in := range rows {
		show, norm, bad := key(in)
		r := ImportRowResult{Sheet: sheet, Row: in.Row, Key: show}
		switch {
		case bad != "":
			r.Errors = append(r.Errors, bad)
		case seen[norm] != 0:
			r.Errors = append(r.Errors, fmt.Sprintf("Trùng với dòng %d", seen[norm]))
		default:
			seen[norm] = in.Row
			if err := fn(in, &r); err != nil {
				return err
			}
		}
		im.add(r)
	}
	return nil
}

// diffList gom các thay đổi "Nhãn: cũ → mới".
type diffList []string

func (d *diffList) add(label, oldV, newV string) {
	if oldV != newV {
		*d = append(*d, change(label, oldV, newV))
	}
}

// ---------- Đọc ô ----------

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func parseNum(cell string) (float64, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(cell), "%"))
	if !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1) // Excel tiếng Việt dùng dấu phẩy thập phân
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// intCell: ô trống → cur; còn lại phải là số nguyên.
func intCell(label, cell string, cur int, errs *[]string) int {
	if cell == "" {
		return cur
	}
	v, ok := parseNum(cell)
	if !ok || v != math.Trunc(v) {
		*errs = append(*errs, fmt.Sprintf("%s phải là số nguyên, đang là %q", label, cell))
		return cur
	}
	return int(v)
}

// floatCell: ô trống → cur; còn lại phải là số.
func floatCell(label, cell string, cur float64, errs *[]string) float64 {
	if cell == "" {
		return cur
	}
	v, ok := parseNum(cell)
	if !ok {
		*errs = append(*errs, fmt.Sprintf("%s phải là số, đang là %q", label, cell))
		return cur
	}
	return v
}

// optIntCell / optFloatCell: như trên nhưng giá trị không bắt buộc ("-" = bỏ, nil).
func optIntCell(label, cell string, cur *int, errs *[]string) *int {
	switch cell {
	case "":
		return cur
	case ClearMark:
		return nil
	}
	v := intCell(label, cell, 0, errs)
	return &v
}

func optFloatCell(label, cell string, cur *float64, errs *[]string) *float64 {
	switch cell {
	case "":
		return cur
	case ClearMark:
		return nil
	}
	v := floatCell(label, cell, 0, errs)
	return &v
}

// boolCell đọc Có / Không (nhận cả x, yes, no, 1, 0). Ô trống → cur.
func boolCell(label, cell string, cur bool, errs *[]string) bool {
	switch strings.ToLower(cell) {
	case "":
		return cur
	case "có", "co", "x", "yes", "y", "1", "true":
		return true
	case "không", "khong", "no", "n", "0", "false":
		return false
	}
	*errs = append(*errs, fmt.Sprintf("%s phải là Có hoặc Không, đang là %q", label, cell))
	return cur
}

func yesNo(b bool) string {
	if b {
		return cellYes
	}
	return cellNo
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptrText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func intPtrText(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func floatPtrText(p *float64) string {
	if p == nil {
		return ""
	}
	return fmtNum(*p)
}

// loadPercent hiển thị hệ số tải (0.35) dạng phần trăm "35".
func loadPercent(p *float64) string {
	if p == nil {
		return ""
	}
	return fmtNum(math.Round(*p*10000) / 100)
}

func nullText(s sql.NullString) string { return s.String }
