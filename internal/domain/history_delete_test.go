package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func TestCreateIssue(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	if _, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "Server", Target: "SN-A"}); !isRule(err) {
		t.Fatalf("thiếu nội dung phải bị chặn, err = %v", err)
	}
	it, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: " Server ", Target: "SN-A", Detail: "Sai nhãn", Todo: "Dán lại nhãn"})
	if err != nil {
		t.Fatal(err)
	}
	if it.Kind != "Server" || it.Todo == nil || *it.Todo != "Dán lại nhãn" {
		t.Errorf("mục vừa thêm: %+v", it)
	}
	if n := count(t, d, `SELECT count(*) FROM pending_issues WHERE resolved_at IS NULL AND target = 'SN-A'`); n != 1 {
		t.Error("chưa thêm mục")
	}
	if n := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'issue' AND action = 'Thêm mục cần chuẩn hóa'`); n != 1 {
		t.Error("thiếu lịch sử thêm mục (quy tắc 12)")
	}
}

func TestDeleteHistory(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	for _, target := range []string{"A", "B", "C"} {
		if _, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "K", Target: target, Detail: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := domain.DeleteHistory(ctx, d, importer, domain.HistoryDelete{}); !isRule(err) {
		t.Fatalf("không chọn dòng nào phải bị chặn, err = %v", err)
	}
	ids := []int64{}
	page, err := domain.ListHistory(ctx, d.R, domain.HistoryFilter{ObjectTypes: []string{"issue"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range page.Items[:2] {
		ids = append(ids, h.ID)
	}
	n, err := domain.DeleteHistory(ctx, d, importer, domain.HistoryDelete{IDs: ids})
	if err != nil || n != 2 {
		t.Fatalf("xóa dòng đã chọn: %d %v", n, err)
	}
	// Còn 1 dòng issue + 1 dòng "Xóa lịch sử".
	if c := count(t, d, `SELECT count(*) FROM history`); c != 2 {
		t.Errorf("còn %d dòng, muốn 2", c)
	}
	// Xóa tất cả theo bộ lọc: chỉ dòng issue.
	n, err = domain.DeleteHistory(ctx, d, importer, domain.HistoryDelete{All: true, Filter: domain.HistoryFilter{ObjectTypes: []string{"issue"}}})
	if err != nil || n != 1 {
		t.Fatalf("xóa theo bộ lọc: %d %v", n, err)
	}
	// Xóa toàn bộ: chỉ còn đúng một dòng ghi lại lần xóa này.
	if _, err := domain.DeleteHistory(ctx, d, importer, domain.HistoryDelete{All: true}); err != nil {
		t.Fatal(err)
	}
	if c := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'history' AND action = 'Xóa lịch sử'`); c != 1 {
		t.Errorf("sau khi xóa toàn bộ phải còn đúng 1 dòng ghi lần xóa, có %d", c)
	}
	if c := count(t, d, `SELECT count(*) FROM history`); c != 1 {
		t.Errorf("còn %d dòng, muốn 1", c)
	}
}
