package xlsx_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
	"github.com/vphnguyen/servermngt/internal/xlsx"
)

// Xuất template kèm dữ liệu rồi đọc lại: phải ra đúng các dòng, và import lại không có thay đổi.
func TestTemplateRoundTrip(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	cat, err := domain.LoadTemplateCatalog(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.Exec(`UPDATE servers SET function_name = 'db' WHERE serial = 'SN-A'`); err != nil {
		t.Fatal(err)
	}
	// Dữ liệu cho các sheet mới: cụm có vị trí, building có mô tả, lỗ không dùng có lý do, IP có hostname.
	if _, err := d.W.Exec(`
UPDATE switch_clusters SET room_id = 1 WHERE id = 1;
UPDATE buildings SET description = 'Tòa A', address = '1 Lê Lợi' WHERE id = 1;
UPDATE switch_ports SET unusable_reason = 'hỏng' WHERE id = 4;
UPDATE server_model_ports SET port_type = 'SFP28' WHERE id = 1;
UPDATE switch_models SET port_type = 'SFP28' WHERE id = 1;
UPDATE ips SET hostname = 'web-01', mac = 'aa:bb:cc:dd:ee:ff' WHERE address = '10.0.0.10';
INSERT INTO ips(address, range_id, server_id, status, owner) VALUES ('10.0.0.50', 1, NULL, 'Reserved', 'NOC');`); err != nil {
		t.Fatal(err)
	}
	servers, _ := domain.ListServers(ctx, d.R)
	ranges, _ := domain.ListRanges(ctx, d.R)
	extra, err := domain.ExportSheets(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	b, err := xlsx.BuildTemplate(cat, xlsx.TemplateData{Servers: servers, Ranges: ranges, Extra: extra})
	if err != nil {
		t.Fatal(err)
	}
	data, err := xlsx.Parse(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Servers) != 2 { // server thu hồi không xuất
		t.Fatalf("servers = %+v", data.Servers)
	}
	s := data.Servers[0]
	if s.Serial != "SN-A" || s.Model != "HLS-2P-4U" || s.Room != "L03_01" || s.Rack != "F12" || s.U != "4" || s.Row != 2 || s.Function != "db" {
		t.Errorf("dòng server: %+v", s)
	}
	if len(data.Ranges) != 4 || data.Ranges[0].Link == "" {
		t.Fatalf("ranges = %+v", data.Ranges)
	}
	res, err := domain.PreviewImport(ctx, d, audit.Actor{Name: "test"}, data)
	if err != nil {
		t.Fatal(err)
	}
	if res.HasErrors() || res.Servers.Unchanged != 2 || res.Ranges.Unchanged != 4 || len(res.Rows) != 0 {
		t.Errorf("nhập lại file vừa xuất phải không đổi gì: %+v %+v %+v", res.Servers, res.Ranges, res.Rows)
	}
	// Mọi sheet mới đều có dòng và đều "Không đổi".
	want := map[string]int{
		domain.SheetSite: 1, domain.SheetBuilding: 1, domain.SheetRoom: 1, domain.SheetRack: 2, domain.SheetZone: 1,
		domain.SheetVLAN: 2, domain.SheetCluster: 2, domain.SheetSwitchModel: 1, domain.SheetServerModel: 2,
		domain.SheetModelPort: 5, domain.SheetSwitch: 2, domain.SheetSwitchPort: 1, domain.SheetCable: 2, domain.SheetIP: 3,
	}
	got := map[string]int{}
	for _, s := range res.Sheets {
		if s.Created+s.Updated+s.Errors > 0 {
			t.Errorf("sheet %s: %+v", s.Sheet, s.ImportSummary)
		}
		got[s.Sheet] = s.Unchanged
	}
	for sheet, n := range want {
		if got[sheet] != n {
			t.Errorf("sheet %s: %d dòng không đổi, muốn %d (dữ liệu %v)", sheet, got[sheet], n, data.Sheets[sheet])
		}
	}

	// Template trắng vẫn có đủ sheet.
	b, err = xlsx.BuildTemplate(cat, xlsx.TemplateData{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.GetSheetList(); len(got) != 4+len(domain.ExtraSheets) {
		t.Errorf("sheet: %v", got)
	}
}

func TestParseColumnsAnyOrderAndMissing(t *testing.T) {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "server") // không phân biệt hoa thường
	_ = f.SetSheetRow("server", "A1", &[]any{"U bắt đầu", "Rack", "DC/Hall", "Ghi chú", "Nhóm", "Model*", "Serial"})
	_ = f.SetSheetRow("server", "A2", &[]any{12, "F1", "L03_01", "", "", "M", "  SN-1 "})
	_ = f.SetSheetRow("server", "A4", &[]any{"", "", "", "", "", "", ""})
	buf, _ := f.WriteToBuffer()
	data, err := xlsx.Parse(buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Servers) != 1 || data.Servers[0].Serial != "SN-1" || data.Servers[0].U != "12" || data.Servers[0].Model != "M" {
		t.Fatalf("%+v", data.Servers)
	}

	g := excelize.NewFile()
	_ = g.SetSheetName("Sheet1", "Range")
	_ = g.SetSheetRow("Range", "A1", &[]any{"CIDR", "Loại"})
	buf, _ = g.WriteToBuffer()
	if _, err := xlsx.Parse(buf); !xlsx.IsFormatError(err) {
		t.Errorf("thiếu cột phải báo lỗi định dạng, err = %v", err)
	}
	if _, err := xlsx.Parse(bytes.NewReader([]byte("không phải excel"))); !xlsx.IsFormatError(err) {
		t.Errorf("file rác phải báo lỗi định dạng, err = %v", err)
	}
}
