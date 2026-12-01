package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestListServers(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	rows, err := domain.ListServers(context.Background(), d.R)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("muốn 3 server, được %d", len(rows))
	}
	byS := map[string]domain.ServerRow{}
	for _, r := range rows {
		byS[r.Serial] = r
	}

	a := byS["SN-A"]
	if a.Location != "L03_01.F12.U4_7" || a.Retired || a.Rack != "F12" {
		t.Errorf("SN-A vị trí sai: %+v", a)
	}
	if a.PortsTotal != 3 || a.PortsConnected != 2 || a.IPCount != 2 || a.IPWarnings != 1 {
		t.Errorf("SN-A đếm sai: ports %d/%d, ip %d, cảnh báo %d", a.PortsConnected, a.PortsTotal, a.IPCount, a.IPWarnings)
	}
	if a.PowerW == nil || *a.PowerW != 1120 {
		t.Errorf("SN-A công suất sai: %v", a.PowerW)
	}
	if a.Name == nil || *a.Name != "srv-a" {
		t.Errorf("SN-A tên sai: %v", a.Name)
	}
	if len(a.Ports) != 3 || a.Ports[0].Name != "port0" || a.Ports[0].SwitchPort != "et-0/0/0" ||
		a.Ports[0].Switch != "LEAF-01" || a.Ports[2].Name != "mgmt" || a.Ports[2].Switch != "" {
		t.Errorf("SN-A port sai: %+v", a.Ports)
	}
	if len(a.IPs) != 2 || a.IPs[0].Address != "10.0.0.10" || a.IPs[0].Kind != "Data" || a.IPs[1].Warning == nil {
		t.Errorf("SN-A IP sai: %+v", a.IPs)
	}

	tmp := byS["TMP-L03_01.F1.U3"]
	if !tmp.SerialIsTemp || tmp.Location != "L03_01.F1.U3" || tmp.PowerW != nil || tmp.Name != nil {
		t.Errorf("server serial tạm sai: %+v", tmp)
	}

	old := byS["SN-OLD"]
	if !old.Retired || old.Location != "" || old.Rack != "" {
		t.Errorf("server thu hồi sai: %+v", old)
	}
}

func TestListSwitches(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	rows, err := domain.ListSwitches(context.Background(), d.R)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("muốn 2 switch, được %d", len(rows))
	}
	s := rows[0]
	if s.Name != "LEAF-01" || s.Cluster == nil || *s.Cluster != "L03" || s.Location != "L03_01.F12.U40" {
		t.Errorf("switch sai: %+v", s)
	}
	if s.MemberCount != 1 || s.PortsTotal != 4 || s.PortsUsed != 2 || s.PortsUnused != 1 {
		t.Errorf("đếm lỗ sai: %+v", s)
	}
}
