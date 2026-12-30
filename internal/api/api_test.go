package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vphnguyen/servermngt/internal/api"
	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/dbtest"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	svc := auth.NewService(d)
	if _, err := svc.CreateUser(context.Background(), audit.Actor{Name: "test"}, "xem", "mat-khau-dai", auth.RoleViewer); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(context.Background(), audit.Actor{Name: "test"}, "qt", "mat-khau-dai", auth.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(context.Background(), audit.Actor{Name: "test"}, "vh", "mat-khau-dai", auth.RoleOperator); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&api.API{DB: d, Auth: svc, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func post(t *testing.T, c *http.Client, url, ctype, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}

func get(t *testing.T, c *http.Client, url string) (*http.Response, []byte) {
	t.Helper()
	res, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func TestRequiresLogin(t *testing.T) {
	srv := newServer(t)
	c := client(t)
	for _, p := range []string{"/api/me", "/api/servers", "/api/switches", "/api/racks", "/api/ranges", "/api/sites"} {
		if res, _ := get(t, c, srv.URL+p); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s khi chưa đăng nhập: %d, muốn 401", p, res.StatusCode)
		}
	}
}

func TestLoginRejectsNonJSON(t *testing.T) {
	srv := newServer(t)
	res := post(t, client(t), srv.URL+"/api/login", "application/x-www-form-urlencoded", "username=xem&password=mat-khau-dai")
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("form login phải bị chặn (CSRF), được %d", res.StatusCode)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	srv := newServer(t)
	res := post(t, client(t), srv.URL+"/api/login", "application/json", `{"username":"xem","password":"sai-mat-khau"}`)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sai mật khẩu: %d", res.StatusCode)
	}
}

func TestLoginListLogout(t *testing.T) {
	srv := newServer(t)
	c := client(t)

	res := post(t, c, srv.URL+"/api/login", "application/json", `{"username":"xem","password":"mat-khau-dai"}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login: %d", res.StatusCode)
	}
	var ck *http.Cookie
	for _, x := range res.Cookies() {
		if x.Name == api.CookieName {
			ck = x
		}
	}
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie phiên sai: %+v", ck)
	}

	res, body := get(t, c, srv.URL+"/api/me")
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"role":"Xem"`) {
		t.Fatalf("/api/me: %d %s", res.StatusCode, body)
	}

	res, body = get(t, c, srv.URL+"/api/servers")
	var servers []map[string]any
	if res.StatusCode != http.StatusOK || json.Unmarshal(body, &servers) != nil || len(servers) != 3 {
		t.Fatalf("/api/servers: %d %s", res.StatusCode, body)
	}

	res, body = get(t, c, srv.URL+"/api/switches")
	var switches []map[string]any
	if res.StatusCode != http.StatusOK || json.Unmarshal(body, &switches) != nil || len(switches) != 2 {
		t.Fatalf("/api/switches: %d %s", res.StatusCode, body)
	}

	if res := post(t, c, srv.URL+"/api/logout", "application/json", "{}"); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	// Dùng lại token cũ (kể cả khi client còn giữ) phải bị từ chối.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/me", nil)
	req.AddCookie(ck)
	r2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token sau logout vẫn dùng được: %d", r2.StatusCode)
	}
}

func login(t *testing.T, srvURL, user string) *http.Client {
	t.Helper()
	c := client(t)
	if res := post(t, c, srvURL+"/api/login", "application/json",
		`{"username":"`+user+`","password":"mat-khau-dai"}`); res.StatusCode != http.StatusOK {
		t.Fatalf("login %s: %d", user, res.StatusCode)
	}
	return c
}

func do(t *testing.T, c *http.Client, method, url, ctype, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Role Xem chỉ đọc; ghi cần Vận hành trở lên (kiểm ở API, không chỉ ở UI).
func TestWritePermissions(t *testing.T) {
	srv := newServer(t)
	viewer := login(t, srv.URL, "xem")
	op := login(t, srv.URL, "vh")

	if code, _ := do(t, viewer, "POST", srv.URL+"/api/servers/1/ips", "application/json", `{"rangeId":1}`); code != http.StatusForbidden {
		t.Fatalf("role Xem gán IP: %d, muốn 403", code)
	}
	if code, body := do(t, viewer, "GET", srv.URL+"/api/servers/1", "", ""); code != http.StatusOK || !strings.Contains(body, `"ports"`) {
		t.Fatalf("role Xem xem chi tiết: %d %s", code, body)
	}

	code, body := do(t, op, "POST", srv.URL+"/api/servers/1/ips", "application/json", `{"rangeId":1,"count":2}`)
	if code != http.StatusOK || !strings.Contains(body, "10.0.0.2") {
		t.Fatalf("Vận hành gán IP: %d %s", code, body)
	}
	code, body = do(t, op, "POST", srv.URL+"/api/servers/2/ips", "application/json", `{"rangeId":1}`)
	if code != http.StatusConflict || !strings.Contains(body, "chưa cắm vào switch") {
		t.Fatalf("vi phạm quy tắc phải trả 409 kèm thông báo: %d %s", code, body)
	}
	if code, _ := do(t, op, "DELETE", srv.URL+"/api/servers/1/connections/1", "", ""); code != http.StatusUnsupportedMediaType {
		t.Fatalf("DELETE không có Content-Type JSON phải bị chặn (CSRF): %d", code)
	}
	if code, _ := do(t, op, "DELETE", srv.URL+"/api/servers/1/connections/1", "application/json", "{}"); code != http.StatusNoContent {
		t.Fatalf("rút dây: %d", code)
	}
	if code, _ := do(t, op, "GET", srv.URL+"/api/servers/999", "", ""); code != http.StatusNotFound {
		t.Fatalf("server không tồn tại: %d", code)
	}
	if code, _ := do(t, op, "GET", srv.URL+"/api/servers/abc", "", ""); code != http.StatusNotFound {
		t.Fatalf("id sai: %d", code)
	}
}

func TestUnknownAPIPath(t *testing.T) {
	srv := newServer(t)
	if res, _ := get(t, client(t), srv.URL+"/api/khong-co"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("muốn 404, được %d", res.StatusCode)
	}
}

func TestSettingsAdminOnly(t *testing.T) {
	srv := newServer(t)
	op := login(t, srv.URL, "vh")
	if code, _ := do(t, op, "PUT", srv.URL+"/api/sites/1", "application/json", `{"name":"X","voltageV":230}`); code != http.StatusForbidden {
		t.Fatalf("Vận hành sửa site: %d, muốn 403", code)
	}
	if code, _ := do(t, op, "PUT", srv.URL+"/api/buildings/1", "application/json", `{"name":"X"}`); code != http.StatusForbidden {
		t.Fatalf("Vận hành sửa building: %d, muốn 403", code)
	}
	admin := login(t, srv.URL, "qt")
	if code, body := do(t, admin, "PUT", srv.URL+"/api/sites/1", "application/json", `{"name":"HN","voltageV":220}`); code != http.StatusNoContent {
		t.Fatalf("Quản trị sửa site: %d %s", code, body)
	}
	if code, body := do(t, admin, "PUT", srv.URL+"/api/sites/1", "application/json", `{"name":"HN","voltageV":5}`); code != http.StatusConflict || !strings.Contains(body, "Điện áp") {
		t.Fatalf("điện áp sai phải 409 kèm thông báo: %d %s", code, body)
	}
	if code, body := do(t, op, "GET", srv.URL+"/api/sites", "", ""); code != http.StatusOK || !strings.Contains(body, `"name":"HN"`) {
		t.Fatalf("GET /api/sites: %d %s", code, body)
	}
}

func TestModelsAdminOnly(t *testing.T) {
	srv := newServer(t)
	op := login(t, srv.URL, "vh")
	body := `{"name":"QFX-4","ports":4,"uHeight":1}`
	for _, p := range []string{"POST /api/models/switches/1/preview", "PUT /api/models/switches/1", "PUT /api/models/servers/1"} {
		method, path, _ := strings.Cut(p, " ")
		if code, _ := do(t, op, method, srv.URL+path, "application/json", body); code != http.StatusForbidden {
			t.Errorf("Vận hành %s: %d, muốn 403", p, code)
		}
	}
	if code, b := do(t, op, "GET", srv.URL+"/api/models/servers", "", ""); code != http.StatusOK || !strings.Contains(b, `"HLS-2P-4U"`) {
		t.Fatalf("GET model server: %d %s", code, b)
	}
	admin := login(t, srv.URL, "qt")
	if code, b := do(t, admin, "POST", srv.URL+"/api/models/switches/1/preview", "application/json", `{"name":"QFX-4","ports":1,"uHeight":1}`); code != http.StatusOK || !strings.Contains(b, "LEAF-01") {
		t.Fatalf("preview model switch: %d %s", code, b)
	}
	if code, b := do(t, admin, "PUT", srv.URL+"/api/models/switches/1", "application/json", `{"name":"QFX-4","ports":1,"uHeight":1}`); code != http.StatusConflict {
		t.Fatalf("bỏ port đang có dây phải 409: %d %s", code, b)
	}
}

func TestCrudAndBulkPermissions(t *testing.T) {
	srv := newServer(t)
	viewer := login(t, srv.URL, "xem")
	op := login(t, srv.URL, "vh")
	admin := login(t, srv.URL, "qt")

	for _, p := range []string{"POST /api/sites", "DELETE /api/sites/1", "POST /api/buildings", "DELETE /api/buildings/1",
		"POST /api/models/servers", "DELETE /api/models/servers/1", "POST /api/models/switches", "DELETE /api/models/switches/1",
		"POST /api/switches/bulk/preview", "POST /api/switches/bulk"} {
		method, path, _ := strings.Cut(p, " ")
		if code, _ := do(t, op, method, srv.URL+path, "application/json", `{}`); code != http.StatusForbidden {
			t.Errorf("Vận hành %s: %d, muốn 403", p, code)
		}
	}
	if code, _ := do(t, viewer, "POST", srv.URL+"/api/servers/bulk", "application/json", `{"ids":[1],"setGroup":true}`); code != http.StatusForbidden {
		t.Errorf("Xem đổi hàng loạt server: %d, muốn 403", code)
	}
	code, body := do(t, op, "POST", srv.URL+"/api/servers/bulk/preview", "application/json", `{"ids":[1,2],"setGroup":true,"group":"G"}`)
	if code != http.StatusOK || !strings.Contains(body, `"changed":2`) {
		t.Fatalf("Vận hành xem trước hàng loạt: %d %s", code, body)
	}
	if code, body := do(t, op, "POST", srv.URL+"/api/servers/bulk", "application/json", `{"ids":[1],"setModel":true,"modelId":2}`); code != http.StatusConflict || !strings.Contains(body, "port1") {
		t.Fatalf("đổi model mất dây phải 409: %d %s", code, body)
	}

	code, body = do(t, admin, "POST", srv.URL+"/api/sites", "application/json", `{"name":"HN"}`)
	if code != http.StatusCreated || !strings.Contains(body, `"id"`) {
		t.Fatalf("thêm site: %d %s", code, body)
	}
	if code, body := do(t, admin, "DELETE", srv.URL+"/api/models/servers/1", "application/json", `{}`); code != http.StatusConflict {
		t.Fatalf("xóa model đang dùng phải 409: %d %s", code, body)
	}
	if code, body := do(t, admin, "POST", srv.URL+"/api/switches/bulk", "application/json", `{"ids":[1],"setCluster":true,"clusterId":1}`); code != http.StatusOK {
		t.Fatalf("Quản trị đổi hàng loạt switch: %d %s", code, body)
	}
	if code, body := do(t, viewer, "GET", srv.URL+"/api/clusters", "", ""); code != http.StatusOK || !strings.Contains(body, "L03") {
		t.Fatalf("GET clusters: %d %s", code, body)
	}
}

// File nhị phân chỉ nhận ở route restore-upload và phải có header xác nhận (chống CSRF).
func TestUploadContentTypeGuard(t *testing.T) {
	srv := newServer(t)
	c := login(t, srv.URL, "qt")
	if code, _ := do(t, c, "POST", srv.URL+"/api/sites", "application/octet-stream", "x"); code != http.StatusUnsupportedMediaType {
		t.Fatalf("octet-stream ở route khác phải 415, được %d", code)
	}
	if code, _ := do(t, c, "POST", srv.URL+api.UploadPath, "application/octet-stream", "x"); code != http.StatusUnsupportedMediaType {
		t.Fatalf("thiếu header xác nhận phải 415, được %d", code)
	}
	req, _ := http.NewRequest("POST", srv.URL+api.UploadPath, strings.NewReader("x"))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Servermngt-Confirm", "RESTORE")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	// API test không bật backup → 404 "chưa bật", nghĩa là đã qua lớp chống CSRF.
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("có header xác nhận phải qua kiểm content-type, được %d", res.StatusCode)
	}
	vh := login(t, srv.URL, "vh")
	req, _ = http.NewRequest("POST", srv.URL+api.UploadPath, strings.NewReader("x"))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Servermngt-Confirm", "RESTORE")
	res, _ = vh.Do(req)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("Vận hành không được restore, được %d", res.StatusCode)
	}
}

func TestHistoryDeleteAdminOnlyAndIssueCreate(t *testing.T) {
	srv := newServer(t)
	op := login(t, srv.URL, "vh")
	admin := login(t, srv.URL, "qt")
	if code, _ := do(t, op, "POST", srv.URL+"/api/history/delete", "application/json", `{"all":true}`); code != http.StatusForbidden {
		t.Errorf("Vận hành xóa lịch sử: %d, muốn 403", code)
	}
	if code, body := do(t, op, "POST", srv.URL+"/api/issues", "application/json", `{"kind":"Server","target":"SN-A","detail":"Sai nhãn"}`); code != http.StatusCreated {
		t.Fatalf("Vận hành thêm mục cần xử lý: %d %s", code, body)
	}
	if code, body := do(t, admin, "POST", srv.URL+"/api/history/delete?type=issue", "application/json", `{"all":true}`); code != http.StatusOK || !strings.Contains(body, `"deleted":1`) {
		t.Fatalf("Quản trị xóa lịch sử theo bộ lọc: %d %s", code, body)
	}
}

// Giao mục cần chuẩn hóa: Vận hành lấy danh sách tên người dùng (Xem thì không), giao cho "xem";
// "xem" thấy mục ở /api/issues/mine, "vh" thì không.
func TestIssueAssignAndMine(t *testing.T) {
	srv := newServer(t)
	op := login(t, srv.URL, "vh")
	viewer := login(t, srv.URL, "xem")
	if code, _ := do(t, viewer, "GET", srv.URL+"/api/users/names", "", ""); code != http.StatusForbidden {
		t.Errorf("Xem lấy danh sách người dùng: %d, muốn 403", code)
	}
	code, body := do(t, op, "GET", srv.URL+"/api/users/names", "", "")
	var names []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if code != http.StatusOK || json.Unmarshal([]byte(body), &names) != nil {
		t.Fatalf("Vận hành lấy danh sách người dùng: %d %s", code, body)
	}
	var xem int64
	for _, n := range names {
		if n.Username == "xem" {
			xem = n.ID
		}
	}
	if strings.Contains(body, "password") || strings.Contains(body, "role") || xem == 0 {
		t.Fatalf("danh sách người dùng chỉ có id + tên: %s", body)
	}
	if code, body := do(t, op, "POST", srv.URL+"/api/issues", "application/json", fmt.Sprintf(`{"kind":"Server","target":"SN-B","detail":"Sai","assigneeId":%d}`, xem)); code != http.StatusCreated || !strings.Contains(body, `"assignee":"xem"`) {
		t.Fatalf("giao mục cho xem: %d %s", code, body)
	}
	if code, body := do(t, viewer, "GET", srv.URL+"/api/issues/mine", "", ""); code != http.StatusOK || !strings.Contains(body, "SN-B") {
		t.Errorf("xem thấy mục của mình: %d %s", code, body)
	}
	if code, body := do(t, op, "GET", srv.URL+"/api/issues/mine", "", ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Errorf("vh không có mục: %d %s", code, body)
	}
	// Xem không giao / sửa / thêm được; Vận hành sửa giao cho mọi người → vh cũng thấy.
	if code, _ := do(t, viewer, "PUT", srv.URL+"/api/issues/1/edit", "application/json", `{"kind":"Server","target":"SN-B","detail":"Sai","assignAll":true}`); code != http.StatusForbidden {
		t.Errorf("Xem sửa / giao mục: %d, muốn 403", code)
	}
	if code, _ := do(t, viewer, "POST", srv.URL+"/api/issues", "application/json", `{"kind":"Server","target":"SN-C","detail":"Sai"}`); code != http.StatusForbidden {
		t.Errorf("Xem thêm mục: %d, muốn 403", code)
	}
	if code, body := do(t, op, "PUT", srv.URL+"/api/issues/1/edit", "application/json", `{"kind":"Server","target":"SN-B","detail":"Sai","assignAll":true}`); code != http.StatusOK || !strings.Contains(body, `"assignAll":true`) {
		t.Fatalf("Vận hành giao mọi người: %d %s", code, body)
	}
	if code, body := do(t, op, "GET", srv.URL+"/api/issues/mine", "", ""); code != http.StatusOK || !strings.Contains(body, "SN-B") {
		t.Errorf("mọi người: vh cũng thấy: %d %s", code, body)
	}
}
