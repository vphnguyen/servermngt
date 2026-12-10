package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestBuildTableAsShown(t *testing.T) {
	b, err := BuildTable(Table{
		Sheet:   "Server",
		Columns: []TableColumn{{Label: "STT", Num: true}, {Label: "Serial"}, {Label: "IP"}},
		Rows: []TableRow{
			{Section: "Rack L03_01.F1 · 2 server"},
			{Cells: []string{"1", "=cmd|' /C calc'!A0", "10.0.0.5\n10.0.0.6 ⚠"}},
			{Cells: []string{"2", "SN2"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := f.GetSheetList(); len(got) != 1 || got[0] != "Server" {
		t.Fatalf("sheet: %v", got)
	}
	rows, _ := f.GetRows("Server")
	if strings.Join(rows[0], "|") != "STT|Serial|IP" {
		t.Errorf("tiêu đề: %v", rows[0])
	}
	if rows[1][0] != "Rack L03_01.F1 · 2 server" {
		t.Errorf("dòng nhóm: %v", rows[1])
	}
	if merged, _ := f.GetMergeCells("Server"); len(merged) != 1 || merged[0].GetStartAxis() != "A2" || merged[0].GetEndAxis() != "C2" {
		t.Errorf("gộp dòng nhóm: %v", merged)
	}
	if rows[2][2] != "10.0.0.5\n10.0.0.6 ⚠" {
		t.Errorf("ô nhiều dòng: %q", rows[2][2])
	}
	// Ô bắt đầu bằng = vẫn là chữ, không thành công thức.
	if fm, _ := f.GetCellFormula("Server", "B3"); fm != "" {
		t.Errorf("ô thành công thức: %q", fm)
	}
	if typ, _ := f.GetCellType("Server", "A3"); typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset {
		t.Errorf("STT không phải số: %v", typ)
	}
	if len(rows[3]) < 2 || rows[3][1] != "SN2" {
		t.Errorf("dòng thiếu ô: %v", rows[3])
	}
}

func TestBuildTableRejects(t *testing.T) {
	if _, err := BuildTable(Table{Sheet: "x"}); !IsFormatError(err) {
		t.Errorf("không có cột: %v", err)
	}
	_, err := BuildTable(Table{Columns: []TableColumn{{Label: "A"}}, Rows: []TableRow{{Cells: []string{"1", "2"}}}})
	if !IsFormatError(err) {
		t.Errorf("thừa ô: %v", err)
	}
	cols := make([]TableColumn, 10)
	rows := make([]TableRow, maxTableCells/10+1)
	if _, err := BuildTable(Table{Columns: cols, Rows: rows}); !IsFormatError(err) {
		t.Errorf("quá nhiều ô: %v", err)
	}
	if got := sheetName(` a/b:[c]*?\ `); got != "abc" {
		t.Errorf("tên sheet: %q", got)
	}
}
