// Package xlsx tạo template Excel (Server, Range) và đọc lại file đã điền.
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
	SheetServer  = "Server"
	SheetRange   = "Range"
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
	guide := [][]string{
		{"Template nhập liệu ServerMNGT"},
		{""},
		{"Cách dùng"},
		{"1. Điền sheet Server và/hoặc Range. Mỗi dòng là một server / một range. Không đổi tên sheet và tiêu đề cột."},
		{"2. Server khớp theo Serial, range khớp theo CIDR: chưa có thì thêm mới, đã có thì cập nhật."},
		{"   Server đã có (trùng serial, hoặc serial mới nhưng trùng đúng DC/Hall + Rack + U bắt đầu của server đang có) chỉ được cập nhật khi tick \"Cho phép cập nhật server đã có\" lúc tải file lên."},
		{"   Khi tick: trùng serial mà vị trí khác → chuyển server (xóa mọi IP, gỡ mọi dây) hoặc khôi phục server thu hồi; trùng vị trí → đổi serial server đang ở đó (ví dụ TMP-... → serial thật)."},
		{"3. Ô để trống = giữ nguyên giá trị đang có. Ô chỉ có dấu \"-\" = xóa giá trị đó."},
		{"4. Cột tiêu đề màu đậm là bắt buộc khi thêm mới. Giá trị hợp lệ xem ở sheet Danh mục (có danh sách thả xuống)."},
		{"5. Tải file lên ở màn Server → Nhập Excel: hệ thống kiểm tra và cho xem trước. Còn dòng lỗi thì không lưu gì."},
		{""},
		{"Giới hạn"},
		{"• Import không đổi model server (ảnh hưởng dây và công suất): làm ở màn Server → Đổi hàng loạt."},
		{"• Range đang có IP: không đổi Loại và Gắn với (quy tắc gán IP theo cụm switch)."},
		{"• Không gán IP, không cắm dây qua import."},
		{"• Sheet Server cần quyền Vận hành; sheet Range cần quyền Quản trị."},
		{fmt.Sprintf("• Tối đa %d dòng mỗi sheet.", domain.MaxImportRows)},
	}
	for i, row := range guide {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetCellValue(SheetGuide, cell, row[0]); err != nil {
			return nil, err
		}
	}
	_ = f.SetCellStyle(SheetGuide, "A1", "A1", bold)
	_ = f.SetCellStyle(SheetGuide, "A3", "A3", bold)
	_ = f.SetCellStyle(SheetGuide, "A10", "A10", bold)
	_ = f.SetColWidth(SheetGuide, "A", "A", 120)
	_ = f.SetCellStyle(SheetGuide, "A4", "A15", wrap)

	// --- Danh mục ---
	if _, err := f.NewSheet(SheetCatalog); err != nil {
		return nil, err
	}
	links := append(append([]string{}, cat.Clusters...), domain.LinkTextUnlinked, domain.LinkTextAnycast, domain.LinkTextParent)
	catCols := []struct {
		title  string
		values []string
	}{
		{"Model server", cat.Models},
		{"DC/Hall", cat.Rooms},
		{"Rack (số U)", cat.Racks},
		{"Gắn với (range)", links},
		{"Zone", cat.Zones},
		{"Loại (range)", []string{"Data", "Mgmt"}},
		{"Trạng thái (range)", domain.RangeStatuses},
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

	sheets := []struct {
		name  string
		cols  []column
		rows  [][]any
		drops map[int]string // cột (0-based) → tiêu đề danh mục
	}{
		{SheetServer, serverColumns, serverRows, map[int]string{1: "Model server", 4: "DC/Hall"}},
		{SheetRange, rangeColumns, rangeRows, map[int]string{3: "Loại (range)", 4: "Zone", 5: "Gắn với (range)", 7: "Trạng thái (range)"}},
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
		return out, formatErr("File không có sheet %q hoặc %q — hãy dùng template tải từ hệ thống", SheetServer, SheetRange)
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
