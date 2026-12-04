package domain_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func count(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.R.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func isRule(err error) bool {
	var rule *domain.RuleError
	return errors.As(err, &rule)
}

func TestSiteBuildingCreateDeleteMovesToDefault(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	hn, err := domain.CreateSite(ctx, d, who, domain.SiteUpdate{Name: "HN"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateSite(ctx, d, who, domain.SiteUpdate{Name: "HN"}); !isRule(err) {
		t.Errorf("trùng tên site phải bị chặn: %v", err)
	}
	if v := count(t, d, `SELECT voltage_v FROM sites WHERE id = ?`, hn); v != 230 {
		t.Errorf("điện áp mặc định phải 230, được %d", v)
	}
	if _, err := domain.CreateBuilding(ctx, d, who, domain.BuildingCreate{SiteID: hn, Name: "B1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateBuilding(ctx, d, who, domain.BuildingCreate{SiteID: hn, Name: "B1"}); !isRule(err) {
		t.Errorf("trùng tên building trong site phải bị chặn: %v", err)
	}

	// Xóa site HCM (id 1): building B1 (có DC L03_01) chuyển sang site mặc định (tự tạo).
	if err := domain.DeleteSite(ctx, d, who, 1); err != nil {
		t.Fatal(err)
	}
	var defSite int64
	if err := d.R.QueryRow(`SELECT id FROM sites WHERE is_default = 1 AND name = ?`, domain.DefaultSiteName).Scan(&defSite); err != nil {
		t.Fatalf("phải có site mặc định: %v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM buildings WHERE id = 1 AND site_id = ?`, defSite); n != 1 {
		t.Fatal("building B1 phải chuyển sang site mặc định")
	}
	if err := domain.DeleteSite(ctx, d, who, defSite); !isRule(err) {
		t.Errorf("site mặc định không xóa được: %v", err)
	}
	// Xóa site HN: B1 của HN trùng tên với B1 đã ở site mặc định → chặn.
	if err := domain.DeleteSite(ctx, d, who, hn); !isRule(err) || !strings.Contains(err.Error(), "B1") {
		t.Errorf("trùng tên building ở site mặc định phải bị chặn: %v", err)
	}

	// Xóa building B1 (id 1): DC chuyển sang building mặc định; rack vẫn còn.
	if err := domain.DeleteBuilding(ctx, d, who, 1); err != nil {
		t.Fatal(err)
	}
	var defBld int64
	if err := d.R.QueryRow(`SELECT id FROM buildings WHERE is_default = 1`).Scan(&defBld); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM rooms WHERE building_id = ?`, defBld); n != 1 {
		t.Fatal("DC L03_01 phải chuyển sang building mặc định")
	}
	if err := domain.DeleteBuilding(ctx, d, who, defBld); !isRule(err) {
		t.Errorf("building mặc định không xóa được: %v", err)
	}
	racks, _ := domain.ListRacks(ctx, d.R)
	if len(racks) != 2 || racks[0].Building != domain.DefaultBuildingName {
		t.Fatalf("rack phải còn và thuộc building mặc định: %+v", racks)
	}

	sites, _ := domain.ListSites(ctx, d.R)
	var defaults int
	for _, s := range sites {
		if s.IsDefault {
			defaults++
		}
	}
	if defaults != 1 {
		t.Errorf("phải có đúng 1 site mặc định, được %d", defaults)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE action IN ('Xóa site', 'Xóa building')`); n != 2 {
		t.Errorf("phải ghi lịch sử xóa, được %d", n)
	}
}

func TestModelCreateDelete(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	psu, watt := 2, 800.0
	id, err := domain.CreateServerModel(ctx, d, who, domain.ServerModelUpdate{
		Name: "NEW-2U", UHeight: 2, PSUCount: &psu, PSUWatt: &watt,
		Ports: []domain.ModelPort{{ID: 99, Name: "port0", Kind: "Data", Speed: "25g"}, {Name: "mgmt", Kind: "Mgmt", Speed: "1G"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM server_model_ports WHERE model_id = ? AND speed = '25G'`, id); n != 1 {
		t.Fatal("port mới phải được tạo, tốc độ chuẩn hóa")
	}
	if _, err := domain.CreateServerModel(ctx, d, who, domain.ServerModelUpdate{Name: "NEW-2U", UHeight: 1}); !isRule(err) {
		t.Errorf("trùng tên model: %v", err)
	}
	// Model 1 còn server (kể cả server thu hồi) → chặn.
	if err := domain.DeleteServerModel(ctx, d, who, 1); !isRule(err) || !strings.Contains(err.Error(), "thu hồi") {
		t.Errorf("model đang dùng phải bị chặn: %v", err)
	}
	if err := domain.DeleteServerModel(ctx, d, who, id); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM server_model_ports WHERE model_id = ?`, id); n != 0 {
		t.Fatal("port của model đã xóa phải bị xóa")
	}

	sw, err := domain.CreateSwitchModel(ctx, d, who, domain.SwitchModelCreate{Name: "PAIR", Ports: 48, MemberCount: 2, UHeight: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CreateSwitchModel(ctx, d, who, domain.SwitchModelCreate{Name: "X", Ports: 48, MemberCount: 0, UHeight: 1}); !isRule(err) {
		t.Errorf("số member 0 phải lỗi: %v", err)
	}
	if err := domain.DeleteSwitchModel(ctx, d, who, 1); !isRule(err) {
		t.Errorf("model switch đang dùng phải bị chặn: %v", err)
	}
	if err := domain.DeleteSwitchModel(ctx, d, who, sw); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type IN ('server_model', 'switch_model')`); n != 4 {
		t.Errorf("phải có 4 dòng lịch sử model, được %d", n)
	}
}

func TestServerBulkFieldsPreviewDoesNotWrite(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}

	req := domain.ServerBulkRequest{IDs: []int64{1, 2, 2}, SetGroup: true, Group: " G2 ", SetNote: true, Note: "kiểm kê", NoteAppend: true,
		SetStatus: true, Status: domain.StatusRunning}
	imp, err := domain.PreviewServerBulk(ctx, d, who, req)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Selected != 2 || imp.Changed != 2 || len(imp.Blocks) != 0 {
		t.Fatalf("preview sai: %+v", imp)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE group_name = 'G2'`); n != 0 {
		t.Fatal("preview không được ghi")
	}
	if n := count(t, d, `SELECT count(*) FROM history`); n != 0 {
		t.Fatal("preview không được ghi lịch sử")
	}

	if _, err := domain.ServerBulk(ctx, d, who, req); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE group_name = 'G2' AND note = 'kiểm kê' AND manual_status = 'Đang chạy'`); n != 2 {
		t.Fatal("nhóm/ghi chú/trạng thái chưa đổi")
	}
	// Thêm vào cuối ghi chú có sẵn.
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetNote: true, Note: "lần 2", NoteAppend: true}); err != nil {
		t.Fatal(err)
	}
	var note string
	_ = d.R.QueryRow(`SELECT note FROM servers WHERE id = 1`).Scan(&note)
	if note != "kiểm kê\nlần 2" {
		t.Errorf("ghi chú nối sai: %q", note)
	}
	// Function: đặt, ghi lịch sử, hiện trong danh sách; để trống = bỏ.
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1, 2}, SetFunction: true, Function: " k8s-worker "}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE function_name = 'k8s-worker'`); n != 2 {
		t.Fatalf("function chưa đổi cho 2 server, được %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_id = 1 AND new_value LIKE '%k8s-worker%'`); n != 1 {
		t.Errorf("đổi function phải ghi lịch sử, được %d", n)
	}
	list, err := domain.ListServers(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	if list[0].Function == nil || *list[0].Function != "k8s-worker" {
		t.Errorf("danh sách server phải có function: %+v", list[0].Function)
	}
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetFunction: true, Function: ""}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 1 AND function_name IS NULL`); n != 1 {
		t.Error("function để trống phải về NULL")
	}
	// Server đã thu hồi (không có vị trí) không đặt lại "Đang chạy" hàng loạt.
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{3}, SetStatus: true, Status: domain.StatusRunning}); !isRule(err) {
		t.Errorf("khôi phục hàng loạt phải bị chặn: %v", err)
	}
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}}); !isRule(err) {
		t.Errorf("không chọn trường nào phải lỗi: %v", err)
	}
}

func TestServerBulkModelBlocksLostCablesThenUnplug(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}

	// Server 1 (model 1: port0, port1, mgmt) cắm port0, port1. Model 2 không có port1 → chặn.
	imp, err := domain.PreviewServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetModel: true, ModelID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(imp.Blocks) != 1 || !strings.Contains(imp.Blocks[0], "port1") {
		t.Fatalf("phải chặn vì mất dây port1: %+v", imp)
	}
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetModel: true, ModelID: 2}); !isRule(err) {
		t.Fatalf("lưu phải bị chặn: %v", err)
	}

	// Gỡ dây data cùng lúc → đổi được; IP giữ lại, gắn cờ.
	imp, err = domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetModel: true, ModelID: 2, UnplugData: true})
	if err != nil {
		t.Fatal(err)
	}
	if imp.CablesRemoved != 2 || imp.IPsFlagged != 1 || imp.Changed != 1 {
		t.Fatalf("tác động sai: %+v", imp)
	}
	if n := count(t, d, `SELECT count(*) FROM servers WHERE id = 1 AND model_id = 2`); n != 1 {
		t.Fatal("model chưa đổi")
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE server_id = 1 AND warning IS NOT NULL`); n != 2 {
		t.Fatal("IP phải giữ lại và gắn cờ")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_id = 1 AND action IN ('Rút dây (hàng loạt)', 'Đổi model')`); n != 2 {
		t.Errorf("thiếu lịch sử, được %d", n)
	}
}

func TestServerBulkModelKeepsCablesByPortName(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}
	// Model 3: cùng tên port với model 1, 1U → giữ dây, công suất đổi.
	if _, err := d.W.Exec(`
INSERT INTO server_models(id, name, u_height) VALUES (3, 'SAME-PORTS-1U', 1);
INSERT INTO server_model_ports(id, model_id, name, kind, speed) VALUES (10, 3, 'port0', 'Data', '10G'), (11, 3, 'PORT1', 'Data', '10G');`); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, SetModel: true, ModelID: 3}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM connections WHERE server_id = 1 AND model_port_id IN (10, 11)`); n != 2 {
		t.Fatal("dây phải chuyển sang port cùng tên của model mới")
	}

	// Model 4 cao 40U: server 2 (F1 U3) vượt nóc rack 42U → chặn.
	if _, err := d.W.Exec(`INSERT INTO server_models(id, name, u_height) VALUES (4, 'TALL', 41)`); err != nil {
		t.Fatal(err)
	}
	imp, err := domain.PreviewServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{2}, SetModel: true, ModelID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(imp.Blocks) == 0 || !strings.Contains(imp.Blocks[0], "vượt") {
		t.Fatalf("phải chặn vượt nóc rack: %+v", imp)
	}
}

func TestServerBulkRetireAndDeleteIPs(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "vh"}

	imp, err := domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1}, DeleteDataIPs: true})
	if err != nil {
		t.Fatal(err)
	}
	if imp.IPsDeleted != 2 || count(t, d, `SELECT count(*) FROM ips WHERE server_id = 1`) != 0 {
		t.Fatalf("phải xóa 2 IP data: %+v", imp)
	}

	if _, err := d.W.Exec(`INSERT INTO ips(address, range_id, server_id) VALUES ('10.0.0.20', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	// Thu hồi kèm gỡ dây: không đếm trùng dây, không báo IP bị gắn cờ (IP đã bị xóa).
	imp, err = domain.ServerBulk(ctx, d, who, domain.ServerBulkRequest{IDs: []int64{1, 3}, SetStatus: true, Status: domain.StatusRetired, UnplugData: true})
	if err != nil {
		t.Fatal(err)
	}
	if imp.Retired != 1 || imp.IPsDeleted != 1 || imp.CablesRemoved != 2 || imp.IPsFlagged != 0 {
		t.Fatalf("thu hồi sai (server 3 đã thu hồi, bỏ qua): %+v", imp)
	}
	var rack sql.NullInt64
	var status string
	_ = d.R.QueryRow(`SELECT rack_id, manual_status FROM servers WHERE id = 1`).Scan(&rack, &status)
	if rack.Valid || status != domain.StatusRetired {
		t.Fatal("server phải được giải phóng U và đặt Thu hồi")
	}
	var oldV string
	_ = d.R.QueryRow(`SELECT old_value FROM history WHERE object_id = 1 AND action = 'Thu hồi'`).Scan(&oldV)
	if !strings.Contains(oldV, "10.0.0.20") {
		t.Errorf("lịch sử thu hồi phải ghi danh sách IP: %s", oldV)
	}
}

func TestSwitchBulk(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	who := audit.Actor{Name: "qt"}

	if _, err := domain.SwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1}, SetKind: true, Kind: "Router"}); !isRule(err) {
		t.Errorf("loại sai phải lỗi: %v", err)
	}

	// Đổi cụm LEAF-01 sang MGMT: IP 10.0.0.10 của server 1 (range cụm L03) bị gắn cờ.
	mgmt := int64(2)
	imp, err := domain.SwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1}, SetCluster: true, ClusterID: &mgmt, SetKind: true, Kind: "LEAF"})
	if err != nil {
		t.Fatal(err)
	}
	if imp.Changed != 1 || imp.IPsFlagged != 1 {
		t.Fatalf("tác động đổi cụm sai: %+v", imp)
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE address = '10.0.0.10' AND warning IS NOT NULL`); n != 1 {
		t.Fatal("IP phải bị gắn cờ")
	}
	// Đổi lại cụm L03 → gỡ cờ.
	l03 := int64(1)
	imp, err = domain.SwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1}, SetCluster: true, ClusterID: &l03})
	if err != nil {
		t.Fatal(err)
	}
	if imp.IPsCleared != 2 {
		t.Fatalf("đổi lại cụm phải gỡ cờ cả 2 IP: %+v", imp)
	}

	// Model 2 port/member: LEAF-01 có dây ở port 0, 1 → giữ được; port 2, 3 bị bỏ.
	if _, err := d.W.Exec(`INSERT INTO switch_models(id, name, ports, member_count, u_height) VALUES (2, 'SMALL', 2, 1, 1), (3, 'TINY', 1, 1, 1), (4, 'PAIR', 4, 2, 1)`); err != nil {
		t.Fatal(err)
	}
	imp, err = domain.PreviewSwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1, 2}, SetModel: true, ModelID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(imp.Blocks) != 1 || !strings.Contains(imp.Blocks[0], "LEAF-01") {
		t.Fatalf("TINY bỏ port đang có dây → chặn LEAF-01: %+v", imp)
	}
	imp, _ = domain.PreviewSwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1}, SetModel: true, ModelID: 4})
	if len(imp.Blocks) != 1 || !strings.Contains(imp.Blocks[0], "member") {
		t.Fatalf("khác số member phải chặn: %+v", imp)
	}
	imp, err = domain.SwitchBulk(ctx, d, who, domain.SwitchBulkRequest{IDs: []int64{1, 2}, SetModel: true, ModelID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if imp.PortsRemoved != 2 || imp.Changed != 2 {
		t.Fatalf("đổi model sai: %+v", imp)
	}
	if n := count(t, d, `SELECT count(*) FROM switch_ports p JOIN switch_members m ON m.id = p.member_id WHERE m.switch_id = 1`); n != 2 {
		t.Fatalf("LEAF-01 phải còn 2 port, được %d", n)
	}
}
