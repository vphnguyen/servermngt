package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func cidrs(fs []domain.FreeSubnet) string {
	var s []string
	for _, f := range fs {
		s = append(s, f.CIDR+"@"+f.Master)
	}
	return strings.Join(s, " ")
}

func TestFindFreeSubnets(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := d.W.Exec(`INSERT INTO ip_ranges(id, cidr, kind, link) VALUES (10, '10.50.0.0/16', 'Data', 'Parent');
INSERT INTO ip_ranges(id, cidr, parent_id, kind, link) VALUES (11, '10.50.0.0/24', 10, 'Data', 'Unlinked')`); err != nil {
		t.Fatal(err)
	}
	got, err := domain.FindFreeSubnets(ctx, d.R, domain.FindSubnetReq{First: "10.50.0.5", Last: "10.50.3.255", Bits: 24, Max: 10})
	if err != nil {
		t.Fatal(err)
	}
	if want := "10.50.1.0/24@10.50.0.0/16 10.50.2.0/24@10.50.0.0/16 10.50.3.0/24@10.50.0.0/16"; cidrs(got) != want {
		t.Errorf("trong Master Subnet: %s", cidrs(got))
	}
	// Subnet lá (không phải Master) chiếm chỗ: không có khối trống bên trong.
	got, _ = domain.FindFreeSubnets(ctx, d.R, domain.FindSubnetReq{First: "10.0.0.0", Last: "10.0.1.255", Bits: 25, Max: 10})
	if cidrs(got) != "10.0.1.0/25@ 10.0.1.128/25@" {
		t.Errorf("bỏ qua subnet lá: %s", cidrs(got))
	}
	got, _ = domain.FindFreeSubnets(ctx, d.R, domain.FindSubnetReq{First: "10.50.0.0", Last: "10.50.255.255", Bits: 24, Max: 2})
	if len(got) != 2 {
		t.Errorf("giới hạn số kết quả: %v", got)
	}
	for _, bad := range []domain.FindSubnetReq{{First: "x", Last: "10.0.0.1", Bits: 24}, {First: "10.0.0.9", Last: "10.0.0.1", Bits: 24}, {First: "10.0.0.0", Last: "10.0.0.9", Bits: 33}} {
		if _, err := domain.FindFreeSubnets(ctx, d.R, bad); !isRule(err) {
			t.Errorf("%+v phải lỗi: %v", bad, err)
		}
	}
}

func TestSplitRange(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	// IP rơi vào network của subnet mới → chặn.
	ipID, err := domain.CreateIP(ctx, d, op, 1, domain.IPSave{Address: "10.0.0.64"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := domain.PreviewSplitRange(ctx, d, op, 1, domain.SplitReq{Bits: 26})
	if err != nil || len(res.Blocks) != 1 || !strings.Contains(res.Blocks[0], "10.0.0.64") {
		t.Fatalf("IP thành network phải bị chặn: %v %+v", err, res)
	}
	if _, err := domain.SplitRange(ctx, d, op, 1, domain.SplitReq{Bits: 26}); !isRule(err) {
		t.Fatalf("lưu khi bị chặn: %v", err)
	}
	if err := domain.DeleteIP(ctx, d, op, ipID); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []domain.SplitReq{{Bits: 24}, {Bits: 31}, {Bits: 22}} {
		if _, err := domain.PreviewSplitRange(ctx, d, op, 1, bad); !isRule(err) {
			t.Errorf("mask %d phải lỗi: %v", bad.Bits, err)
		}
	}

	// Không giữ subnet cũ: thay bằng 4 subnet /26, IP + gateway về subnet đầu.
	res, err = domain.SplitRange(ctx, d, op, 1, domain.SplitReq{Bits: 26, Prefix: "Web"})
	if err != nil || len(res.Subnets) != 4 || res.IPs != 2 || res.ServerIP != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE id = 1`); n != 0 {
		t.Error("subnet cũ phải bị thay")
	}
	if n := count(t, d, `SELECT count(*) FROM ips i JOIN ip_ranges r ON r.id = i.range_id
 WHERE r.cidr = '10.0.0.0/26' AND r.gateway = '10.0.0.1' AND r.purpose = 'Web-1' AND r.link = 'Cluster'`); n != 2 {
		t.Errorf("IP/gateway/mục đích subnet đầu: %d", n)
	}

	// Giữ làm Master Subnet: subnet cũ thành Parent, 2 subnet con.
	if _, err := domain.SplitRange(ctx, d, op, 2, domain.SplitReq{Bits: 30, Group: true}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE parent_id = 2 AND link = 'Cluster'`); n != 2 {
		t.Errorf("2 subnet con: %d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE id = 2 AND link = 'Parent' AND cluster_id IS NULL AND gateway IS NULL`); n != 1 {
		t.Error("subnet cũ phải thành Master Subnet")
	}
	if _, err := domain.PreviewSplitRange(ctx, d, op, 2, domain.SplitReq{Bits: 30}); !isRule(err) {
		t.Errorf("đã có subnet con thì không chia: %v", err)
	}
}

func TestResizeRange(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)

	// Mở rộng 10.1.0.0/29 → /28.
	res, err := domain.ResizeRange(ctx, d, op, 3, domain.ResizeReq{Bits: 28})
	if err != nil || res.Subnets[0] != "10.1.0.0/28" {
		t.Fatalf("%v %+v", err, res)
	}
	// Chồng lên subnet khác.
	res, err = domain.PreviewResizeRange(ctx, d, op, 3, domain.ResizeReq{Bits: 14})
	if err != nil || len(res.Blocks) == 0 || !strings.Contains(strings.Join(res.Blocks, " "), "chồng lên") {
		t.Errorf("chồng lấn: %v %+v", err, res)
	}
	// Thu hẹp làm IP rơi ra ngoài (quy tắc 5).
	res, err = domain.PreviewResizeRange(ctx, d, op, 1, domain.ResizeReq{Bits: 29})
	if err != nil || len(res.Blocks) == 0 || !strings.Contains(strings.Join(res.Blocks, " "), "10.0.0.10") {
		t.Errorf("IP ra ngoài: %v %+v", err, res)
	}
	if _, err := domain.ResizeRange(ctx, d, op, 1, domain.ResizeReq{Bits: 29}); !isRule(err) {
		t.Errorf("lưu khi bị chặn: %v", err)
	}
	// Không vượt khỏi Master Subnet.
	if _, err := d.W.Exec(`INSERT INTO ip_ranges(id, cidr, kind, link) VALUES (10, '10.60.0.0/24', 'Data', 'Parent');
INSERT INTO ip_ranges(id, cidr, parent_id, kind, link) VALUES (11, '10.60.0.0/26', 10, 'Data', 'Unlinked')`); err != nil {
		t.Fatal(err)
	}
	res, _ = domain.PreviewResizeRange(ctx, d, op, 11, domain.ResizeReq{Bits: 23})
	if len(res.Blocks) == 0 {
		t.Errorf("vượt Master Subnet phải bị chặn: %+v", res)
	}
	// Master Subnet thu hẹp làm subnet con ra ngoài.
	res, _ = domain.PreviewResizeRange(ctx, d, op, 10, domain.ResizeReq{Bits: 27})
	if len(res.Blocks) == 0 {
		t.Errorf("subnet con ra ngoài phải bị chặn: %+v", res)
	}
}

func TestDeleteRange(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.SplitRange(ctx, d, op, 1, domain.SplitReq{Bits: 25, Group: true}); err != nil {
		t.Fatal(err)
	}
	res, err := domain.PreviewDeleteRange(ctx, d, op, 1)
	if err != nil || len(res.Subnets) != 3 || res.IPs != 2 || res.ServerIP != 2 || len(res.Servers) != 1 || res.Servers[0] != "SN-A" {
		t.Fatalf("%v %+v", err, res)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE id = 1 OR parent_id = 1`); n != 3 {
		t.Fatal("xem trước không được xóa")
	}
	if _, err := domain.DeleteRange(ctx, d, op, 1); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE cidr LIKE '10.0.0.%'`); n != 0 {
		t.Errorf("còn %d subnet", n)
	}
	if n := count(t, d, `SELECT count(*) FROM ips WHERE address LIKE '10.0.0.%'`); n != 0 {
		t.Errorf("còn %d IP", n)
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'server' AND action = 'Gỡ IP (xóa subnet)'`); n != 1 {
		t.Errorf("lịch sử server: %d", n)
	}
	if _, err := domain.DeleteRange(ctx, d, op, 999); err != domain.ErrNotFound {
		t.Errorf("không có: %v", err)
	}
}

// Ngày tạo: subnet mới mặc định hôm nay, sửa được (nhận DD/MM/YYYY), "-" xóa, sai định dạng thì lỗi.
func TestRangeCreatedOn(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.70.0.0/24", Kind: "Data", Link: "Anycast", Ticket: "HT-1"}}); err != nil {
		t.Fatal(err)
	}
	var created, ticket string
	if err := d.R.QueryRow(`SELECT created_on, ticket FROM ip_ranges WHERE cidr = '10.70.0.0/24'`).Scan(&created, &ticket); err != nil ||
		created != domain.Today() || ticket != "HT-1" {
		t.Fatalf("%v %q %q", err, created, ticket)
	}
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.70.0.0/24", CreatedOn: "05/03/2024"}}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM ip_ranges WHERE cidr = '10.70.0.0/24' AND created_on = '2024-03-05'`); n != 1 {
		t.Error("sửa ngày tạo")
	}
	if _, err := domain.SaveRanges(ctx, d, op, []domain.ImportRange{{Row: 1, CIDR: "10.70.0.0/24", CreatedOn: "31/13/2024"}}); !isRule(err) {
		t.Errorf("ngày sai phải lỗi: %v", err)
	}
	for in, want := range map[string]string{"2024-03-05": "2024-03-05", "5/3/2024": "2024-03-05", "x": ""} {
		if got, _ := domain.ParseDate(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}
