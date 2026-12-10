package xlsx

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// Giới hạn bảng xuất (dữ liệu từ trình duyệt).
const (
	maxTableColumns = 64
	maxTableRows    = 100_000
	maxTableCells   = 300_000 // dòng × cột: excelize dựng cả file trong RAM
	maxCellChars    = 32_767  // giới hạn của Excel cho một ô
)

// Table là một bảng trên web, xuất ra Excel đúng như đang hiện: cùng cột, cùng thứ tự, cùng nội dung ô.
type Table struct {
	Sheet   string        `json:"sheet"`
	Columns []TableColumn `json:"columns"`
	Rows    []TableRow    `json:"rows"`
}

// TableColumn là tiêu đề một cột; Num = cột số (canh phải, ô là số nguyên thì ghi dạng số).
type TableColumn struct {
	Label string `json:"label"`
	Num   bool   `json:"num"`
}

// TableRow là một dòng dữ liệu (Cells) hoặc một dòng nhóm (Section, gộp ngang mọi cột).
type TableRow struct {
	Section string   `json:"section,omitempty"`
	Cells   []string `json:"cells,omitempty"`
}

// Validate kiểm tra kích thước bảng; lỗi là ErrFormat (lỗi dữ liệu gửi lên).
func (t Table) Validate() error {
	if len(t.Columns) == 0 || len(t.Columns) > maxTableColumns {
		return formatErr("Bảng phải có từ 1 đến %d cột", maxTableColumns)
	}
	if len(t.Rows) > maxTableRows {
		return formatErr("Bảng quá %d dòng", maxTableRows)
	}
	if len(t.Rows)*len(t.Columns) > maxTableCells {
		return formatErr("Bảng quá lớn (tối đa %d ô); hãy lọc bớt hoặc ẩn bớt cột", maxTableCells)
	}
	for i, r := range t.Rows {
		if r.Section == "" && len(r.Cells) > len(t.Columns) {
			return formatErr("Dòng %d có nhiều ô hơn số cột", i+1)
		}
	}
	return nil
}

// sheetName bỏ ký tự Excel không cho phép trong tên sheet, tối đa 31 ký tự.
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	s = strings.Trim(s, "'")
	if utf8.RuneCountInString(s) > 31 {
		s = string([]rune(s)[:31])
	}
	if s == "" {
		s = "Sheet1"
	}
	return s
}

// clip cắt ô quá giới hạn của Excel.
func clip(s string) string {
	if utf8.RuneCountInString(s) <= maxCellChars {
		return s
	}
	return string([]rune(s)[:maxCellChars])
}

// BuildTable dựng file .xlsx một sheet từ bảng: dòng tiêu đề in đậm + cố định + lọc, dòng nhóm gộp ngang,
// ô nhiều dòng (\n) tự xuống dòng, độ rộng cột theo nội dung. Ô luôn ghi dạng chữ (không bao giờ là công thức),
// trừ cột số có ô là số nguyên.
func BuildTable(t Table) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	f := excelize.NewFile()
	defer f.Close()
	name := sheetName(t.Sheet)
	if err := f.SetSheetName("Sheet1", name); err != nil {
		return nil, err
	}

	head, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8EEF7"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    []excelize.Border{{Type: "bottom", Color: "9AA5B1", Style: 1}},
	})
	if err != nil {
		return nil, err
	}
	section, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "1D4ED8"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F1F3F6"}},
	})
	if err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	if err != nil {
		return nil, err
	}
	num, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", Horizontal: "right", WrapText: true}})
	if err != nil {
		return nil, err
	}

	ncol := len(t.Columns)
	widths := make([]int, ncol)
	lastCol, _ := excelize.ColumnNumberToName(ncol)
	for c, col := range t.Columns {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		if err := f.SetCellStr(name, cell, clip(col.Label)); err != nil {
			return nil, err
		}
		widths[c] = utf8.RuneCountInString(col.Label) + 3 // chỗ cho nút lọc
	}
	if err := f.SetCellStyle(name, "A1", lastCol+"1", head); err != nil {
		return nil, err
	}

	for i, r := range t.Rows {
		row := i + 2
		first, _ := excelize.CoordinatesToCellName(1, row)
		if r.Section != "" {
			last, _ := excelize.CoordinatesToCellName(ncol, row)
			if err := f.SetCellStr(name, first, clip(r.Section)); err != nil {
				return nil, err
			}
			if ncol > 1 {
				if err := f.MergeCell(name, first, last); err != nil {
					return nil, err
				}
			}
			if err := f.SetCellStyle(name, first, last, section); err != nil {
				return nil, err
			}
			continue
		}
		for c := range ncol {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			v := ""
			if c < len(r.Cells) {
				v = clip(r.Cells[c])
			}
			style := text
			if t.Columns[c].Num {
				style = num
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					if err := f.SetCellInt(name, cell, n); err != nil {
						return nil, err
					}
				} else if err := f.SetCellStr(name, cell, v); err != nil {
					return nil, err
				}
			} else if err := f.SetCellStr(name, cell, v); err != nil {
				return nil, err
			}
			if err := f.SetCellStyle(name, cell, cell, style); err != nil {
				return nil, err
			}
			for _, line := range strings.Split(v, "\n") {
				widths[c] = max(widths[c], utf8.RuneCountInString(line)+2)
			}
		}
	}

	for c, w := range widths {
		col, _ := excelize.ColumnNumberToName(c + 1)
		if err := f.SetColWidth(name, col, col, float64(min(max(w, 6), 60))); err != nil {
			return nil, err
		}
	}
	if err := f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	if len(t.Rows) > 0 {
		if err := f.AutoFilter(name, "A1:"+lastCol+strconv.Itoa(len(t.Rows)+1), nil); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
