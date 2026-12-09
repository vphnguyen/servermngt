// Package xlsx tạo template Excel (Server, Range và các sheet trong domain.ExtraSheets) và đọc lại file đã điền.
// Chỉ lo định dạng file; kiểm tra nghiệp vụ nằm ở domain (PreviewImport / ApplyImport).
package xlsx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/vphnguyen/servermngt/internal/domain"
)

// Tên sheet.
const (
	SheetGuide   = "Hướng dẫn"
	SheetServer  = domain.SheetServer
	SheetRange   = domain.SheetRange
	SheetCatalog = "Danh mục"
)

// Giới hạn khi đọc file tải lên (chống file nén "bom").
const (
	MaxUploadBytes    = 10 << 20
	maxUnzipBytes     = 200 << 20
	maxUnzipXMLBytes  = 100 << 20
	validationMaxRows = domain.MaxImportRows + 1
)

type column struct {
	header   string
	width    float64
	required bool   // bắt buộc với dòng thêm mới
	text     bool   // định dạng ô là chữ (giữ nguyên serial dạng số, số 0 đầu)
	note     string // chú thích ở dòng hướng dẫn
	optional bool   // file thiếu hẳn cột này vẫn đọc được (cột thêm sau, file từ template cũ)
}

var serverColumns = []column{
	{header: "Serial", width: 24, required: true, text: true, note: "Khóa để khớp server. Serial tạm bắt đầu bằng TMP-"},
	{header: "Model", width: 22, required: true, note: "Theo sheet Danh mục. Chỉ dùng khi thêm mới"},
	{header: "Nhóm", width: 16},
	{header: "Function", width: 18, note: "Chức năng của server, ví dụ web, db, k8s-worker", optional: true},
	{header: "Ghi chú", width: 36},
	{header: "DC/Hall", width: 12, required: true, text: true, note: "Ví dụ L03_01. Chỉ dùng khi thêm mới"},
	{header: "Rack", width: 10, required: true, text: true, note: "Ví dụ F12"},
	{header: "U bắt đầu", width: 11, required: true, note: "U thấp nhất server chiếm"},
}

var rangeColumns = []column{
	{header: "CIDR", width: 18, required: true, text: true, note: "Ví dụ 10.0.0.0/24. Khóa để khớp range"},
	{header: "Dải mẹ", width: 18, text: true, note: "Để trống: tự chọn dải nhỏ nhất chứa range này"},
	{header: "VLAN", width: 14, text: true},
	{header: "Loại", width: 8, required: true, note: "Data hoặc Mgmt"},
	{header: "Zone", width: 12, note: "Zone chưa có sẽ được tạo"},
	{header: "Gắn với", width: 14, required: true, note: "Tên cụm switch, hoặc Chưa gắn / Anycast / Dải mẹ"},
	{header: "Gateway", width: 15, text: true},
	{header: "Trạng thái", width: 15, note: "Đang dùng / Dự định / Không còn dùng"},
	{header: "Mục đích", width: 20},
	{header: "Ticket", width: 12, text: true},
	{header: "Ghi chú", width: 30},
}

// TemplateData là dữ liệu điền sẵn vào template (rỗng = template trắng).
type TemplateData struct {
	Servers []domain.ServerRow
	Ranges  []domain.RangeRow
	Extra   map[string][][]string // sheet mới → dòng (domain.ExportSheets)
}

// extraColumns chuyển cột của sheet mới sang column.
func extraColumns(spec domain.SheetSpec) []column {
	out := make([]column, len(spec.Columns))
	for i, c := range spec.Columns {
		out[i] = column{header: c.Header, width: c.Width, required: c.Required, text: c.Text, note: c.Note}
	}
	return out
}

// BuildTemplate tạo file Excel gồm Hướng dẫn, Server, Range, Danh mục.
func BuildTemplate(cat domain.TemplateCatalog, data TemplateData) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	header, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"2563EB"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	required, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1E40AF"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	textStyle, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@" = chữ
	if err != nil {
		return nil, err
	}
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}})
	if err != nil {
		return nil, err
	}
	wrap, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return nil, err
	}

	// --- Hướng dẫn ---
	if err := f.SetSheetName("Sheet1", SheetGuide); err != nil {
		return nil, err
	}
	guide := []string{
		"Template nhập liệu ServerMNGT",
		"",
		"# Cách dùng",
		"1. Điền sheet cần nhập, để trống (hoặc xóa) sheet không dùng. Mỗi dòng là một đối tượng. Không đổi tên sheet và tiêu đề cột.",
		"2. Mỗi sheet khớp theo khóa (xem từng sheet bên dưới): chưa có thì thêm mới, đã có thì cập nhật. Import không xóa đối tượng nào.",
		"   Server đã có (trùng serial, hoặc serial mới nhưng trùng đúng DC/Hall + Rack + U bắt đầu của server đang có) chỉ được cập nhật khi tick \"Cho phép cập nhật server đã có\" lúc tải file lên.",
		"   Khi tick: trùng serial mà vị trí khác → chuyển server (xóa mọi IP, gỡ mọi dây) hoặc khôi phục server thu hồi; trùng vị trí → đổi serial server đang ở đó (ví dụ TMP-... → serial thật).",
		"3. Ô để trống = giữ nguyên giá trị đang có. Ô chỉ có dấu \"-\" = xóa giá trị đó.",
		"4. Cột tiêu đề màu đậm là bắt buộc khi thêm mới. Giá trị hợp lệ xem ở sheet Danh mục (có danh sách thả xuống).",
		"5. Tải file lên ở màn Server → Nhập Excel: hệ thống kiểm tra và cho xem trước. Còn dòng lỗi thì không lưu gì.",
		"6. Các sheet được xử lý theo thứ tự: " + strings.Join(domain.SheetOrder, " → ") + ", nên một file có thể vừa thêm rack, switch vừa cắm dây, cấp IP.",
		"",
		"# Từng sheet",
		"Server: khớp theo Serial. Không đổi model server qua import (làm ở màn Server → Đổi hàng loạt).",
		"Range: khớp theo CIDR. Range đang có IP: không đổi Loại và Gắn với (quy tắc gán IP theo cụm switch).",
	}
	for _, s := range domain.ExtraSheets {
		guide = append(guide, s.Guide)
	}
	admin := []string{SheetRange}
	oper := []string{SheetServer}
	for _, s := range domain.ExtraSheets {
		if s.Admin {
			admin = append(admin, s.Name)
		} else {
			oper = append(oper, s.Name)
		}
	}
	guide = append(guide, "",
		"# Quyền và giới hạn",
		"• Quyền Vận hành nhập được: "+strings.Join(oper, ", ")+".",
		"• Cần quyền Quản trị: "+strings.Join(admin, ", ")+".",
		fmt.Sprintf("• Tối đa %d dòng mỗi sheet.", domain.MaxImportRows),
	)
	for i, line := range guide {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetCellValue(SheetGuide, cell, strings.TrimPrefix(line, "# ")); err != nil {
			return nil, err
		}
		if i == 0 || strings.HasPrefix(line, "# ") {
			_ = f.SetCellStyle(SheetGuide, cell, cell, bold)
		} else {
			_ = f.SetCellStyle(SheetGuide, cell, cell, wrap)
		}
	}
	_ = f.SetColWidth(SheetGuide, "A", "A", 120)

	// --- Danh mục ---
	if _, err := f.NewSheet(SheetCatalog); err != nil {
		return nil, err
	}
	links := append(append([]string{}, cat.Clusters...), domain.LinkTextUnlinked, domain.LinkTextAnycast, domain.LinkTextParent)
	catCols := []struct {
		title  string
		values []string
	}{
		{domain.CatServerModel, cat.Models},
		{domain.CatRoom, cat.Rooms},
		{domain.CatRackWithUnits, cat.Racks},
		{domain.CatRangeLink, links},
		{domain.CatZone, cat.Zones},
		{domain.CatRangeKind, []string{"Data", "Mgmt"}},
		{domain.CatRangeStatus, domain.RangeStatuses},
		{domain.CatSite, cat.Sites},
		{domain.CatCluster, cat.Clusters},
		{domain.CatSwitchModel, cat.SwitchModels},
		{domain.CatSwitch, cat.Switches},
		{domain.CatPortType, cat.PortTypes},
		{domain.CatYesNo, []string{"Có", "Không"}},
		{domain.CatRoomKind, []string{"DC", "Hall"}},
		{domain.CatVLANKind, []string{"Public", "Local", "Zone"}},
		{domain.CatPortKind, []string{"Data", "Mgmt"}},
		{domain.CatIPStatus, domain.IPStatuses},
	}
	refs := map[string]string{} // tiêu đề → vùng tham chiếu cho dropdown
	for i, c := range catCols {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetCellValue(SheetCatalog, col+"1", c.title); err != nil {
			return nil, err
		}
		_ = f.SetCellStyle(SheetCatalog, col+"1", col+"1", header)
		for j, v := range c.values {
			if err := f.SetCellStr(SheetCatalog, col+strconv.Itoa(j+2), v); err != nil {
				return nil, err
			}
		}
		_ = f.SetColWidth(SheetCatalog, col, col, 22)
		if n := len(c.values); n > 0 {
			refs[c.title] = fmt.Sprintf("'%s'!$%s$2:$%s$%d", SheetCatalog, col, col, n+1)
		}
	}

	// --- Server, Range ---
	serverRows := make([][]any, 0, len(data.Servers))
	for _, s := range data.Servers {
		if s.Retired {
			continue
		}
		u := ""
		if s.UStart != nil {
			u = strconv.Itoa(*s.UStart)
		}
		serverRows = append(serverRows, []any{s.Serial, s.Model, deref(s.Group), deref(s.Function), deref(s.Note), s.Room, s.Rack, intOrText(u)})
	}
	byID := map[int64]string{}
	for _, r := range data.Ranges {
		byID[r.ID] = r.CIDR
	}
	rangeRows := make([][]any, 0, len(data.Ranges))
	for _, r := range data.Ranges {
		parent := ""
		if r.ParentID != nil {
			parent = byID[*r.ParentID]
		}
		rangeRows = append(rangeRows, []any{r.CIDR, parent, deref(r.VLAN), r.Kind, deref(r.Zone),
			domain.LinkText(r.Link, r.Cluster), deref(r.Gateway), deref(r.Status), deref(r.Purpose), deref(r.Ticket), deref(r.Note)})
	}

	type sheetOut struct {
		name  string
		cols  []column
		rows  [][]any
		drops map[int]string // cột (0-based) → tiêu đề danh mục
	}
	sheets := []sheetOut{
		{SheetServer, serverColumns, serverRows, map[int]string{1: domain.CatServerModel, 5: domain.CatRoom}},
		{SheetRange, rangeColumns, rangeRows, map[int]string{3: domain.CatRangeKind, 4: domain.CatZone, 5: domain.CatRangeLink, 7: domain.CatRangeStatus}},
	}
	for _, spec := range domain.ExtraSheets {
		sh := sheetOut{name: spec.Name, cols: extraColumns(spec), drops: map[int]string{}}
		for i, c := range spec.Columns {
			if c.Drop != "" {
				sh.drops[i] = c.Drop
			}
		}
		for _, r := range data.Extra[spec.Name] {
			row := make([]any, len(r))
			for i, v := range r {
				row[i] = v
				if i < len(spec.Columns) && !spec.Columns[i].Text {
					row[i] = numOrText(v)
				}
			}
			sh.rows = append(sh.rows, row)
		}
		sheets = append(sheets, sh)
	}
	for _, sh := range sheets {
		if _, err := f.NewSheet(sh.name); err != nil {
			return nil, err
		}
		for i, c := range sh.cols {
			col, _ := excelize.ColumnNumberToName(i + 1)
			if err := f.SetCellValue(sh.name, col+"1", c.header); err != nil {
				return nil, err
			}
			st := header
			if c.required {
				st = required
			}
			_ = f.SetCellStyle(sh.name, col+"1", col+"1", st)
			_ = f.SetColWidth(sh.name, col, col, c.width)
			if c.text {
				_ = f.SetColStyle(sh.name, col, textStyle)
			}
			if c.note != "" {
				_ = f.AddComment(sh.name, excelize.Comment{Cell: col + "1", Author: "ServerMNGT", Text: c.note})
			}
			if title, ok := sh.drops[i]; ok {
				if ref, ok := refs[title]; ok {
					dv := excelize.NewDataValidation(true) // không chặn giá trị khác (ví dụ "-")
					dv.SetSqref(fmt.Sprintf("%s2:%s%d", col, col, validationMaxRows))
					dv.SetSqrefDropList(ref)
					_ = f.AddDataValidation(sh.name, dv)
				}
			}
		}
		for j, row := range sh.rows {
			cell, _ := excelize.CoordinatesToCellName(1, j+2)
			if err := f.SetSheetRow(sh.name, cell, &row); err != nil {
				return nil, err
			}
		}
		_ = f.SetPanes(sh.name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		if len(sh.rows) > 0 {
			last, _ := excelize.CoordinatesToCellName(len(sh.cols), len(sh.rows)+1)
			_ = f.AutoFilter(sh.name, "A1:"+last, nil)
		}
	}
	// Mở file ở sheet Server.
	if idx, err := f.GetSheetIndex(SheetServer); err == nil {
		f.SetActiveSheet(idx)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// numOrText ghi số dạng số (cột không phải chữ), còn lại giữ chuỗi.
func numOrText(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "eEnN") {
		return f
	}
	return s
}

// intOrText ghi U dạng số để Excel không báo "số lưu dạng chữ".
func intOrText(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

// ErrFormat: file không đọc được hoặc sai cấu trúc; Error() hiển thị thẳng cho người dùng.
type ErrFormat struct{ Msg string }

func (e *ErrFormat) Error() string { return e.Msg }

func formatErr(format string, a ...any) error { return &ErrFormat{Msg: fmt.Sprintf(format, a...)} }

// Parse đọc file đã điền. Sheet nào không có thì bỏ qua; dòng trống bỏ qua.
func Parse(r io.Reader) (domain.ImportData, error) {
	var out domain.ImportData
	raw, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return out, err
	}
	if len(raw) > MaxUploadBytes {
		return out, formatErr("File quá lớn (tối đa %d MB)", MaxUploadBytes>>20)
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw), excelize.Options{
		UnzipSizeLimit: maxUnzipBytes, UnzipXMLSizeLimit: maxUnzipXMLBytes,
	})
	if err != nil {
		return out, formatErr("Không đọc được file Excel (.xlsx): %v", err)
	}
	defer f.Close()

	found := false
	for _, name := range f.GetSheetList() {
		if spec, ok := domain.SheetSpecByName(name); ok {
			found = true
			rows, err := readSheet(f, name, extraColumns(spec))
			if err != nil {
				return out, err
			}
			for _, r := range rows {
				cells := make(map[string]string, len(spec.Columns))
				for i, c := range spec.Columns {
					cells[c.Header] = r.v[i]
				}
				if out.Sheets == nil {
					out.Sheets = map[string][]domain.SheetRow{}
				}
				out.Sheets[spec.Name] = append(out.Sheets[spec.Name], domain.SheetRow{Row: r.row, Cells: cells})
			}
			continue
		}
		switch {
		case strings.EqualFold(strings.TrimSpace(name), SheetServer):
			found = true
			rows, err := readSheet(f, name, serverColumns)
			if err != nil {
				return out, err
			}
			for _, r := range rows {
				out.Servers = append(out.Servers, domain.ImportServer{
					Row: r.row, Serial: r.v[0], Model: r.v[1], Group: r.v[2], Function: r.v[3], Note: r.v[4], Room: r.v[5], Rack: r.v[6], U: r.v[7],
				})
			}
		case strings.EqualFold(strings.TrimSpace(name), SheetRange):
			found = true
			rows, err := readSheet(f, name, rangeColumns)
			if err != nil {
				return out, err
			}
			for _, r := range rows {
				out.Ranges = append(out.Ranges, domain.ImportRange{
					Row: r.row, CIDR: r.v[0], Parent: r.v[1], VLAN: r.v[2], Kind: r.v[3], Zone: r.v[4], Link: r.v[5],
					Gateway: r.v[6], Status: r.v[7], Purpose: r.v[8], Ticket: r.v[9], Note: r.v[10],
				})
			}
		}
	}
	if !found {
		return out, formatErr("File không có sheet nhập liệu nào (Server, Range, Site, Rack, Switch, Đấu nối, IP…) — hãy dùng template tải từ hệ thống")
	}
	return out, nil
}

type sheetRow struct {
	row int
	v   []string // theo thứ tự cột của template
}

func normHeader(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(s), "*")), " "))
}

// readSheet đọc theo tiêu đề cột (chấp nhận đổi thứ tự cột). Thiếu cột → lỗi.
func readSheet(f *excelize.File, sheet string, cols []column) ([]sheetRow, error) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, formatErr("Không đọc được sheet %s: %v", sheet, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	pos := make([]int, len(cols))
	have := map[string]int{}
	for i, h := range rows[0] {
		if _, dup := have[normHeader(h)]; !dup {
			have[normHeader(h)] = i
		}
	}
	var missing []string
	for i, c := range cols {
		p, ok := have[normHeader(c.header)]
		switch {
		case ok:
			pos[i] = p
		case c.optional:
			pos[i] = -1 // file làm từ template cũ: cột này để trống
		default:
			missing = append(missing, c.header)
		}
	}
	if len(missing) > 0 {
		return nil, formatErr("Sheet %s thiếu cột: %s (dòng 1 phải là tiêu đề như template)", sheet, strings.Join(missing, ", "))
	}
	var out []sheetRow
	for i, raw := range rows[1:] {
		v := make([]string, len(cols))
		empty := true
		for j, p := range pos {
			if p >= 0 && p < len(raw) {
				v[j] = strings.TrimSpace(raw[p])
				if v[j] != "" {
					empty = false
				}
			}
		}
		if empty {
			continue
		}
		if len(out) >= domain.MaxImportRows {
			return nil, formatErr("Sheet %s có quá %d dòng", sheet, domain.MaxImportRows)
		}
		out = append(out, sheetRow{row: i + 2, v: v})
	}
	return out, nil
}

// IsFormatError cho biết err là lỗi định dạng file (báo thẳng cho người dùng).
func IsFormatError(err error) bool {
	var fe *ErrFormat
	return errors.As(err, &fe)
}
