package api_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func postBody(t *testing.T, c *http.Client, url string, body any) (*http.Response, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res, out
}

func TestAdminEndpointsRoles(t *testing.T) {
	srv := newServer(t)
	xem, qt := login(t, srv.URL, "xem"), login(t, srv.URL, "qt")
	for _, p := range []string{"/api/overview", "/api/history", "/api/import/template"} {
		if res, body := get(t, xem, srv.URL+p); res.StatusCode != http.StatusOK {
			t.Errorf("Xem %s: %d %s", p, res.StatusCode, body)
		}
	}
	for _, p := range []string{"/api/users", "/api/backup"} {
		if res, _ := get(t, xem, srv.URL+p); res.StatusCode != http.StatusForbidden {
			t.Errorf("Xem %s: %d, muốn 403", p, res.StatusCode)
		}
	}
	if res, body := get(t, qt, srv.URL+"/api/users"); res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"username":"vh"`) {
		t.Errorf("Quản trị /api/users: %d %s", res.StatusCode, body)
	}
	if res, body := postBody(t, qt, srv.URL+"/api/users", map[string]string{"username": "moi", "password": "ngan", "role": "Xem"}); res.StatusCode != http.StatusConflict ||
		!strings.Contains(string(body), "8 ký tự") {
		t.Errorf("mật khẩu ngắn: %d %s", res.StatusCode, body)
	}
	if res, _ := postBody(t, xem, srv.URL+"/api/users", map[string]string{"username": "moi", "password": "mat-khau-dai", "role": "Xem"}); res.StatusCode != http.StatusForbidden {
		t.Errorf("Xem tạo user: %d", res.StatusCode)
	}
	if res, body := postBody(t, xem, srv.URL+"/api/export/xlsx", map[string]any{
		"sheet": "Server", "columns": []map[string]any{{"label": "Serial"}}, "rows": []map[string]any{{"cells": []string{"SN1"}}},
	}); res.StatusCode != http.StatusOK || !bytes.HasPrefix(body, []byte("PK")) {
		t.Errorf("Xem xuất Excel: %d %.200s", res.StatusCode, body)
	}
	if res, _ := get(t, xem, srv.URL+"/api/history?"+strings.Repeat("type=a&", 101)); res.StatusCode != http.StatusBadRequest {
		t.Errorf("quá nhiều giá trị lọc: %d, muốn 400", res.StatusCode)
	}
	if res, _ := postBody(t, xem, srv.URL+"/api/export/xlsx", map[string]any{"sheet": "x"}); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bảng rỗng: %d, muốn 400", res.StatusCode)
	}
	res, _ := get(t, xem, srv.URL+"/api/import/template?data=1")
	if res.Header.Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		!strings.Contains(res.Header.Get("Content-Disposition"), ".xlsx") {
		t.Errorf("template: %v", res.Header)
	}
}

func xlsxFile(t *testing.T, sheet string, rows ...[]any) string {
	t.Helper()
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", sheet)
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow(sheet, cell, &r)
	}
	buf, _ := f.WriteToBuffer()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestImportOverHTTP(t *testing.T) {
	srv := newServer(t)
	vh := login(t, srv.URL, "vh")
	header := []any{"Serial", "Model", "Nhóm", "Ghi chú", "DC/Hall", "Rack", "U bắt đầu"}
	file := xlsxFile(t, "Server", header, []any{"SN-HTTP", "HLS-2P-4U", "", "", "L03_01", "F12", 20})

	res, body := postBody(t, vh, srv.URL+"/api/import/preview", map[string]string{"fileName": "a.xlsx", "data": file})
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"created":1`) {
		t.Fatalf("preview: %d %s", res.StatusCode, body)
	}
	if res, _ := postBody(t, vh, srv.URL+"/api/import/preview", map[string]string{"fileName": "a.csv", "data": file}); res.StatusCode != http.StatusConflict {
		t.Errorf("file không phải .xlsx: %d", res.StatusCode)
	}
	res, body = postBody(t, vh, srv.URL+"/api/import", map[string]string{"fileName": "a.xlsx", "data": file})
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"saved":true`) {
		t.Fatalf("import: %d %s", res.StatusCode, body)
	}
	// Có lỗi: trả 409 kèm kết quả từng dòng.
	bad := xlsxFile(t, "Server", header, []any{"SN-HTTP2", "HLS-2P-4U", "", "", "L03_01", "F12", 20})
	res, body = postBody(t, vh, srv.URL+"/api/import", map[string]string{"fileName": "a.xlsx", "data": bad})
	if res.StatusCode != http.StatusConflict || !strings.Contains(string(body), `"result"`) || !strings.Contains(string(body), "SN-HTTP") {
		t.Errorf("import lỗi: %d %s", res.StatusCode, body)
	}
	// Vận hành không được import sheet Range.
	rng := xlsxFile(t, "Range", []any{"CIDR", "Dải mẹ", "VLAN", "Loại", "Zone", "Gắn với", "Gateway", "Trạng thái", "Mục đích", "Ticket", "Ghi chú"},
		[]any{"172.30.0.0/24", "", "", "Data", "", "L03"})
	if res, body := postBody(t, vh, srv.URL+"/api/import/preview", map[string]string{"fileName": "r.xlsx", "data": rng}); res.StatusCode != http.StatusForbidden {
		t.Errorf("Vận hành import Range: %d %s", res.StatusCode, body)
	}
}
