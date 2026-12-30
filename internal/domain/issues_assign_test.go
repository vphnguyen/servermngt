package domain_test

import (
	"context"
	"testing"

	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Mục cần chuẩn hóa giao cho người dùng: chỉ người đó thấy trong ListMyIssues; đã xử lý thì hết;
// người được giao không tồn tại → chặn; xóa người dùng → mục về chưa giao.
func TestIssueAssignee(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	var ids [2]int64
	for i, name := range []string{"an", "binh"} {
		res, err := d.W.ExecContext(ctx, `INSERT INTO users(username, password_hash, role) VALUES (?, 'x', 'Vận hành')`, name)
		if err != nil {
			t.Fatal(err)
		}
		ids[i], _ = res.LastInsertId()
	}
	an, binh := ids[0], ids[1]

	missing := int64(9999)
	if _, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "Server", Target: "SN-X", Detail: "x", AssigneeID: &missing}); !isRule(err) {
		t.Fatalf("người được giao không tồn tại phải bị chặn, err = %v", err)
	}
	it, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn", AssigneeID: &an})
	if err != nil {
		t.Fatal(err)
	}
	if it.Assignee == nil || *it.Assignee != "an" {
		t.Errorf("mục vừa thêm phải giao cho an: %+v", it)
	}
	if _, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "Subnet", Target: "10.0.0.0/24", Detail: "Thiếu VLAN"}); err != nil {
		t.Fatal(err)
	}

	mine := func(uid int64) []domain.Issue {
		t.Helper()
		out, err := domain.ListMyIssues(ctx, d.R, uid)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := mine(an); len(got) != 1 || got[0].Target != "SN-A" {
		t.Errorf("an phải có đúng 1 mục SN-A: %+v", got)
	}
	if got := mine(binh); len(got) != 0 {
		t.Errorf("binh không có mục nào: %+v", got)
	}
	all, err := domain.ListIssues(ctx, d.R)
	if err != nil || len(all) != 2 {
		t.Fatalf("ListIssues: %v %+v", err, all)
	}

	if err := domain.ResolveIssue(ctx, d, importer, it.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := mine(an); len(got) != 0 {
		t.Errorf("mục đã xử lý không còn trong popup: %+v", got)
	}

	if err := domain.ResolveIssue(ctx, d, importer, it.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.W.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, an); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM pending_issues WHERE target = 'SN-A' AND assignee_id IS NULL`); n != 1 {
		t.Error("xóa người dùng → mục phải về chưa giao")
	}

	names, err := domain.ListUserNames(ctx, d.R)
	if err != nil || len(names) == 0 || names[len(names)-1].Username != "binh" {
		t.Errorf("ListUserNames: %v %+v", err, names)
	}
}

// Sửa mục: đổi nội dung + người được giao; "Mọi người" → ai cũng thấy; sửa không đổi gì thì không ghi lịch sử.
func TestIssueUpdateAndAssignAll(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	var ids [2]int64
	for i, name := range []string{"an", "binh"} {
		res, err := d.W.ExecContext(ctx, `INSERT INTO users(username, password_hash, role) VALUES (?, 'x', 'Xem')`, name)
		if err != nil {
			t.Fatal(err)
		}
		ids[i], _ = res.LastInsertId()
	}
	an, binh := ids[0], ids[1]
	it, err := domain.CreateIssue(ctx, d, importer, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn"})
	if err != nil {
		t.Fatal(err)
	}
	mine := func(uid int64) int {
		t.Helper()
		out, err := domain.ListMyIssues(ctx, d.R, uid)
		if err != nil {
			t.Fatal(err)
		}
		return len(out)
	}
	if mine(an)+mine(binh) != 0 {
		t.Fatal("chưa giao: không ai thấy")
	}
	if _, err := domain.UpdateIssue(ctx, d, importer, it.ID, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: ""}); !isRule(err) {
		t.Errorf("sửa bỏ trống nội dung phải bị chặn: %v", err)
	}
	if _, err := domain.UpdateIssue(ctx, d, importer, 99999, domain.IssueCreate{Kind: "K", Target: "T", Detail: "D"}); err != domain.ErrNotFound {
		t.Errorf("mục không tồn tại: %v", err)
	}
	up, err := domain.UpdateIssue(ctx, d, importer, it.ID, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn serial", AssigneeID: &binh})
	if err != nil || up.Detail != "Sai nhãn serial" || up.AssigneeText() != "binh" {
		t.Fatalf("sửa giao cho binh: %v %+v", err, up)
	}
	if mine(an) != 0 || mine(binh) != 1 {
		t.Error("giao cho binh: chỉ binh thấy")
	}
	up, err = domain.UpdateIssue(ctx, d, importer, it.ID, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn serial", AssignAll: true, AssigneeID: &binh})
	if err != nil || !up.AssignAll || up.AssigneeID != nil || up.AssigneeText() != domain.AssignAllText {
		t.Fatalf("giao cho mọi người: %v %+v", err, up)
	}
	if mine(an) != 1 || mine(binh) != 1 {
		t.Error("mọi người: ai cũng thấy")
	}
	before := count(t, d, `SELECT count(*) FROM history WHERE object_type = 'issue'`)
	if _, err := domain.UpdateIssue(ctx, d, importer, it.ID, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn serial", AssignAll: true}); err != nil {
		t.Fatal(err)
	}
	if count(t, d, `SELECT count(*) FROM history WHERE object_type = 'issue'`) != before {
		t.Error("sửa không đổi gì thì không ghi lịch sử")
	}
	if _, err := domain.UpdateIssue(ctx, d, importer, it.ID, domain.IssueCreate{Kind: "Server", Target: "SN-A", Detail: "Sai nhãn serial"}); err != nil {
		t.Fatal(err)
	}
	if mine(an)+mine(binh) != 0 {
		t.Error("về chưa giao: không ai thấy")
	}
}
