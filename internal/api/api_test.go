package api_test

import (
	"context"
	"encoding/json"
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
	for _, p := range []string{"/api/me", "/api/servers", "/api/switches"} {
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
	if res.StatusCode != http.StatusOK || json.Unmarshal(body, &switches) != nil || len(switches) != 1 {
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

func TestUnknownAPIPath(t *testing.T) {
	srv := newServer(t)
	if res, _ := get(t, client(t), srv.URL+"/api/khong-co"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("muốn 404, được %d", res.StatusCode)
	}
}
