package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Đánh dấu dây lỗi: cờ trên dây + tự tạo mục "Dây lỗi" (giao được cho mọi người); bỏ đánh dấu → mục đã xử lý.
// Chặn: port chưa cắm, đánh dấu 2 lần, bỏ đánh dấu dây không lỗi. Mỗi thao tác ghi lịch sử server.
func TestCableFault(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	who := audit.Actor{Name: "vh"}

	if _, err := domain.SetCableFault(ctx, d, who, 1, 3, domain.CableFaultRequest{Faulty: true}); !isRule(err) {
		t.Fatalf("port chưa cắm phải bị chặn: %v", err)
	}
	if _, err := domain.SetCableFault(ctx, d, who, 1, 1, domain.CableFaultRequest{Faulty: false}); !isRule(err) {
		t.Fatalf("bỏ đánh dấu dây không lỗi phải bị chặn: %v", err)
	}
	issueID, err := domain.SetCableFault(ctx, d, who, 1, 1, domain.CableFaultRequest{Faulty: true, Note: " Đèn link chập chờn ", AssignAll: true})
	if err != nil || issueID == nil {
		t.Fatalf("đánh dấu lỗi: %v %v", err, issueID)
	}
	if _, err := domain.SetCableFault(ctx, d, who, 1, 1, domain.CableFaultRequest{Faulty: true}); !isRule(err) {
		t.Errorf("đánh dấu 2 lần phải bị chặn: %v", err)
	}

	s, err := domain.GetServer(ctx, d.R, 1)
	if err != nil {
		t.Fatal(err)
	}
	var faulty []domain.PortConn
	for _, p := range s.Ports {
		if p.Faulty {
			faulty = append(faulty, p)
		}
	}
	if s.CablesFaulty != 1 || len(faulty) != 1 || faulty[0].ModelPortID != 1 || faulty[0].FaultNote == nil || *faulty[0].FaultNote != "Đèn link chập chờn" {
		t.Fatalf("server phải có đúng 1 dây lỗi (port 1, có ghi chú): %d %+v", s.CablesFaulty, faulty)
	}

	issues, err := domain.ListIssues(ctx, d.R)
	if err != nil {
		t.Fatal(err)
	}
	var it *domain.Issue
	for i := range issues {
		if issues[i].ID == *issueID {
			it = &issues[i]
		}
	}
	if it == nil || it.Kind != domain.CableFaultKind || !it.AssignAll || it.ResolvedAt != nil ||
		it.Target != "(B1.L03_01): F12.U4_7.port0 <---> F12.U40.et-0/0/0" || it.Detail != "Server "+s.Serial+": Đèn link chập chờn" {
		t.Fatalf("mục tự tạo sai: %+v", it)
	}

	if _, err := domain.SetCableFault(ctx, d, who, 1, 1, domain.CableFaultRequest{Faulty: false}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM connections WHERE fault_at IS NOT NULL`); n != 0 {
		t.Error("bỏ đánh dấu: dây hết lỗi")
	}
	if n := count(t, d, `SELECT count(*) FROM pending_issues WHERE id = ? AND resolved_at IS NOT NULL`, *issueID); n != 1 {
		t.Error("bỏ đánh dấu: mục tự tạo phải được đánh dấu đã xử lý")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'server' AND object_id = 1 AND action IN ('Đánh dấu dây lỗi', 'Bỏ đánh dấu dây lỗi')`); n != 2 {
		t.Errorf("lịch sử server: %d dòng, muốn 2", n)
	}

	// Đánh dấu lại, rồi rút dây: dây mất, mục cần chuẩn hóa vẫn còn (người xử lý tự đánh dấu xong).
	if _, err := domain.SetCableFault(ctx, d, who, 1, 2, domain.CableFaultRequest{Faulty: true}); err != nil {
		t.Fatal(err)
	}
	if err := domain.Disconnect(ctx, d, who, 1, 2); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM pending_issues WHERE kind = 'Dây lỗi' AND resolved_at IS NULL`); n != 1 {
		t.Error("rút dây lỗi: mục cần chuẩn hóa vẫn mở")
	}
}
