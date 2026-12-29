package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// sr tạo một dòng sheet mới: sr(2, "Tên", "HN", "Điện áp (V)", "220").
func sr(row int, kv ...string) domain.SheetRow {
	cells := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		cells[kv[i]] = kv[i+1]
	}
	return domain.SheetRow{Row: row, Cells: cells}
}

func sheetSummary(res domain.ImportResult, sheet string) domain.ImportSummary {
	for _, s := range res.Sheets {
		if s.Sheet == sheet {
			return s.ImportSummary
		}
	}
	return domain.ImportSummary{}
}

// Một file dựng từ đầu cả vị trí, mạng, model, switch rồi cắm dây và cấp IP: các sheet chạy theo thứ tự phụ thuộc.
func TestImportSheetsCreateChain(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	data := domain.ImportData{
		Sheets: map[string][]domain.SheetRow{
			domain.SheetSite:        {sr(2, "Tên", "HN", "Điện áp (V)", "220")},
			domain.SheetBuilding:    {sr(2, "Site", "HN", "Tên", "B2", "Địa chỉ", "1 Tràng Tiền")},
			domain.SheetRoom:        {sr(2, "Mã", "L05_01", "Loại", "dc", "Site", "HN", "Building", "B2")},
			domain.SheetRack:        {sr(2, "DC/Hall", "L05_01", "Rack", "R1"), sr(3, "DC/Hall", "L05_01", "Rack", "R2", "Số U", "48", "Ngưỡng (W)", "6000")},
			domain.SheetZone:        {sr(2, "Tên", "Z2", "DMZ", "Không")},
			domain.SheetVLAN:        {sr(2, "VLAN", "vlan-300", "Tên", "App-300", "Loại", "Zone", "Zone", "z2", "Nhãn", "app")},
			domain.SheetCluster:     {sr(2, "Tên", "L05", "DC/Hall", "L05_01", "Ghi chú", "cụm mới")},
			domain.SheetSwitchModel: {sr(2, "Tên", "EX-48", "Số port", "48", "Số member", "1", "Số U", "1", "Loại port", "sfp+")},
			domain.SheetServerModel: {sr(2, "Tên", "M2", "Số U", "2", "Số PSU", "2", "W mỗi PSU", "800", "Hệ số tải (%)", "50")},
			domain.SheetModelPort: {
				sr(2, "Model", "M2", "Port", "port0", "Loại", "Data", "Tốc độ", "10g", "Loại port", "SFP+"),
				sr(3, "Model", "M2", "Port", "mgmt", "Loại", "Mgmt", "Tốc độ", "1G"),
			},
			domain.SheetSwitch:     {sr(2, "Tên", "LEAF-05", "Cụm", "L05", "Model", "EX-48", "DC/Hall", "L05_01", "Rack", "R1", "U bắt đầu", "42")},
			domain.SheetSwitchPort: {sr(2, "Switch", "LEAF-05", "Lỗ", "0/0/47", "Không dùng", "Có", "Lý do", "dự phòng")},
			domain.SheetCable: {
				sr(2, "Serial", "SN-N1", "Port server", "port0", "Switch", "LEAF-05", "Lỗ", "xe-0/0/1"),
				sr(3, "Serial", "SN-N1", "Port server", "MGMT", "Switch", "leaf-05", "Lỗ", "0/0/2"),
			},
			domain.SheetIP: {
				sr(2, "IP", "10.5.0.10", "Serial", "SN-N1", "Hostname", "n1"),
				sr(3, "IP", "10.5.0.20", "Trạng thái", "Reserved", "Người phụ trách", "NOC"),
			},
		},
		Ranges:  []domain.ImportRange{{Row: 2, CIDR: "10.5.0.0/24", VLAN: "300", Kind: "Data", Link: "L05", Gateway: "10.5.0.1"}},
		Servers: []domain.ImportServer{{Row: 2, Serial: "SN-N1", Model: "M2", Room: "L05_01", Rack: "R1", U: "1"}},
	}
	res, err := domain.ApplyImport(ctx, d, importer, data)
	if err != nil {
		t.Fatalf("%v: %+v", err, res.Rows)
	}
	for _, s := range res.Sheets {
		if s.Errors > 0 || s.Created+s.Updated == 0 {
			t.Errorf("sheet %s: %+v", s.Sheet, s.ImportSummary)
		}
	}
	if n := sheetSummary(res, domain.SheetRack).Created; n != 2 {
		t.Errorf("rack tạo %d, muốn 2", n)
	}

	var n int
	q := func(query string, args ...any) int {
		t.Helper()
		if err := d.R.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if q(`SELECT count(*) FROM connections c JOIN servers s ON s.id = c.server_id WHERE s.serial = 'SN-N1'`) != 2 {
		t.Errorf("SN-N1 phải có 2 dây, có %d", n)
	}
	if q(`SELECT count(*) FROM ips i JOIN servers s ON s.id = i.server_id WHERE s.serial = 'SN-N1' AND i.address = '10.5.0.10' AND i.hostname = 'n1'`) != 1 {
		t.Error("10.5.0.10 phải cấp cho SN-N1 kèm hostname")
	}
	if q(`SELECT count(*) FROM ips WHERE address = '10.5.0.20' AND server_id IS NULL AND status = 'Reserved' AND owner = 'NOC'`) != 1 {
		t.Error("10.5.0.20 phải là IP không gắn server")
	}
	if q(`SELECT count(*) FROM switch_ports p JOIN switch_members m ON m.id = p.member_id JOIN switches s ON s.id = m.switch_id
	       WHERE s.name = 'LEAF-05' AND p.port_no = 47 AND p.unusable = 1 AND p.unusable_reason = 'dự phòng'`) != 1 {
		t.Error("lỗ 0/0/47 phải Không dùng")
	}
	if q(`SELECT count(*) FROM switch_clusters c JOIN rooms r ON r.id = c.room_id WHERE c.name = 'L05' AND r.code = 'L05_01'`) != 1 {
		t.Error("cụm L05 phải đặt ở L05_01")
	}
	if q(`SELECT count(*) FROM server_models WHERE name = 'M2' AND abs(load_factor - 0.5) < 1e-9`) != 1 {
		t.Error("hệ số tải 50% phải lưu 0.5")
	}
	if q(`SELECT count(*) FROM server_model_ports p JOIN server_models m ON m.id = p.model_id WHERE m.name = 'M2' AND p.name = 'port0' AND p.port_type = 'sfp+'`) != 1 {
		t.Error("loại port phải theo cách viết ở model switch (sfp+)")
	}
	if q(`SELECT count(*) FROM history WHERE object_type = 'import'`) != 1 {
		t.Error("phải có 1 dòng lịch sử import tổng")
	}
}

// Sửa trên dữ liệu mẫu: các quy tắc chặn vẫn áp dụng như trên web; dây được rút trước khi cắm (chuyển chỗ trong cùng file).
func TestImportSheetsRulesAndUpdates(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	data := domain.ImportData{Sheets: map[string][]domain.SheetRow{
		domain.SheetCluster: {sr(2, "Tên", "L03", "DC/Hall", "L03_01")},
		domain.SheetRack:    {sr(2, "DC/Hall", "L03_01", "Rack", "F12", "Số U", "10"), sr(3, "DC/Hall", "L03_01", "Rack", "F1", "Ngưỡng (W)", "5000")},
		domain.SheetSwitchModel: {
			sr(2, "Tên", "QFX-4", "Số port", "1"),
		},
		domain.SheetSwitchPort: {sr(2, "Switch", "LEAF-01", "Lỗ", "0/0/0", "Không dùng", "Có")},
		domain.SheetVLAN:       {sr(2, "VLAN", "100", "Tên", "App-100", "Loại", "Public", "Zone", "Z1")},
		domain.SheetSwitch:     {sr(2, "Tên", "LEAF-01", "DC/Hall", "L03_01", "Rack", "F12", "U bắt đầu", "4")},
		domain.SheetCable: {
			// Chuyển port0 của SN-A từ 0/0/0 sang 0/0/2; dòng sau cắm TMP vào 0/0/0 vừa trống.
			sr(2, "Serial", "SN-A", "Port server", "port0", "Switch", "LEAF-01", "Lỗ", "0/0/2"),
			sr(3, "Serial", "TMP-L03_01.F1.U3", "Port server", "port0", "Switch", "LEAF-01", "Lỗ", "xe-0/0/0"),
			sr(4, "Serial", "SN-A", "Port server", "port1", "Switch", "-", "Lỗ", "-"),
			sr(5, "Serial", "SN-A", "Port server", "mgmt", "Switch", "LEAF-01", "Lỗ", "0/0/3"), // lỗ Không dùng
			sr(6, "Serial", "SN-A", "Port server", "port9", "Switch", "LEAF-01", "Lỗ", "0/0/1"),
		},
		domain.SheetIP: {
			sr(2, "IP", "10.0.0.10", "Serial", "SN-OLD"),
			sr(3, "IP", "10.0.0.12", "Serial", "TMP-L03_01.F1.U3"), // vừa cắm vào LEAF-01 (cụm L03) ở sheet Đấu nối
			sr(4, "IP", "10.9.0.5", "Serial", "SN-A"),              // SN-A không cắm vào cụm MGMT (quy tắc 1)
			sr(5, "IP", "10.0.0.11", "Ghi chú", "đã kiểm"),
			sr(6, "IP", "10.0.0.0"), // network (quy tắc 2)
		},
	}}
	res, err := domain.PreviewImport(ctx, d, importer, data)
	if err != nil {
		t.Fatal(err)
	}
	expect := func(sheet string, row int, action, errSub string) {
		t.Helper()
		var r domain.ImportRowResult
		found := false
		for _, x := range res.Rows {
			if x.Sheet == sheet && x.Row == row {
				r, found = x, true
			}
		}
		if !found {
			r.Action = domain.ImportUnchanged
		}
		if r.Action != action || errSub != "" && !hasErr(r, errSub) {
			t.Errorf("%s dòng %d: muốn %s %q, được %+v", sheet, row, action, errSub, r)
		}
	}
	expect(domain.SheetCluster, 2, domain.ImportUpdate, "")
	expect(domain.SheetRack, 2, domain.ImportError, "không giảm số U")
	expect(domain.SheetRack, 3, domain.ImportUpdate, "")
	expect(domain.SheetSwitchModel, 2, domain.ImportError, "đang có dây")
	expect(domain.SheetSwitchPort, 2, domain.ImportError, "đang cắm dây")
	expect(domain.SheetVLAN, 2, domain.ImportError, "zone DMZ") // Public + Z1 (DMZ)
	expect(domain.SheetSwitch, 2, domain.ImportError, "chồng lên")
	expect(domain.SheetCable, 2, domain.ImportUpdate, "")
	expect(domain.SheetCable, 3, domain.ImportCreate, "")
	expect(domain.SheetCable, 4, domain.ImportUpdate, "")
	expect(domain.SheetCable, 5, domain.ImportError, "Không dùng")
	expect(domain.SheetCable, 6, domain.ImportError, "không có port")
	expect(domain.SheetIP, 2, domain.ImportError, "không đổi server")
	expect(domain.SheetIP, 3, domain.ImportCreate, "")
	expect(domain.SheetIP, 4, domain.ImportError, "chưa cắm vào switch nào thuộc cụm MGMT")
	expect(domain.SheetIP, 5, domain.ImportUpdate, "")
	expect(domain.SheetIP, 6, domain.ImportError, "giữ chỗ")

	// Xem trước không ghi gì; lưu bị chặn vì còn dòng lỗi.
	var n int
	if err := d.R.QueryRow(`SELECT count(*) FROM connections WHERE server_id = 2`).Scan(&n); err != nil || n != 0 {
		t.Errorf("xem trước không được cắm dây thật: %d %v", n, err)
	}
	if _, err := domain.ApplyImport(ctx, d, importer, data); err == nil {
		t.Error("còn dòng lỗi thì không được lưu")
	}

	// Quyền: sheet Quản trị có dữ liệu thì liệt kê ra; Đấu nối / IP / Zone / VLAN không cần.
	if got := data.AdminSheetsWithRows(); len(got) != 5 {
		t.Errorf("sheet cần Quản trị: %v", got)
	}
}
