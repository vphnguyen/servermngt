// Package api: handler JSON /api/... Kiểm quyền ở đây (không chỉ ở UI); nghiệp vụ gọi domain.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/backup"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
	"github.com/vphnguyen/servermngt/internal/ping"
)

// CookieName là tên cookie phiên.
const CookieName = "servermngt_session"

// API giữ các phụ thuộc của handler.
type API struct {
	DB           *db.DB
	Auth         *auth.Service
	SecureCookie bool // true khi chạy sau HTTPS (Traefik)
	Log          *slog.Logger
	Backup       *backup.Service // nil = tắt chức năng backup (test)
	Ping         *ping.Service   // nil = tắt chức năng ping (test)
}

// Register gắn các route vào mux.
func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/login", a.held(a.login))
	mux.HandleFunc("POST /api/logout", a.held(a.logout))
	mux.Handle("GET /api/me", a.require(auth.RoleViewer, a.me))
	a.registerAdmin(mux)
	a.registerOps(mux)
	a.registerCreate(mux)
	a.registerSwitchEdit(mux)
	a.registerServerEdit(mux)
	a.registerVLANs(mux)
	a.registerIPs(mux)
	a.registerGateways(mux)
	a.registerRacks(mux)
	a.registerRoomsRacks(mux)
	a.registerSubnetOps(mux)
	a.registerPing(mux)
	mux.HandleFunc("GET /api/app-name", a.held(a.appName))
	mux.HandleFunc("GET /api/version", a.appVersion)
	mux.Handle("PUT /api/app-name", a.require(auth.RoleAdmin, a.setAppName))
	mux.Handle("GET /api/servers", a.require(auth.RoleViewer, a.servers))
	mux.Handle("GET /api/switches", a.require(auth.RoleViewer, a.switches))
	mux.Handle("GET /api/racks", a.require(auth.RoleViewer, a.racks))
	mux.Handle("GET /api/ranges", a.require(auth.RoleViewer, a.ranges))
	mux.Handle("GET /api/sites", a.require(auth.RoleViewer, a.sites))
	mux.Handle("POST /api/sites", a.require(auth.RoleAdmin, a.createSite))
	mux.Handle("PUT /api/sites/{id}", a.require(auth.RoleAdmin, a.updateSite))
	mux.Handle("DELETE /api/sites/{id}", a.require(auth.RoleAdmin, a.deleteSite))
	mux.Handle("POST /api/buildings", a.require(auth.RoleAdmin, a.createBuilding))
	mux.Handle("PUT /api/buildings/{id}", a.require(auth.RoleAdmin, a.updateBuilding))
	mux.Handle("DELETE /api/buildings/{id}", a.require(auth.RoleAdmin, a.deleteBuilding))
	mux.Handle("GET /api/clusters", a.require(auth.RoleViewer, a.clusters))
	mux.Handle("POST /api/clusters", a.require(auth.RoleAdmin, a.createCluster))
	mux.Handle("PUT /api/clusters/{id}", a.require(auth.RoleAdmin, a.updateCluster))
	mux.Handle("DELETE /api/clusters/{id}", a.require(auth.RoleAdmin, a.deleteCluster))
	mux.Handle("POST /api/models/servers", a.require(auth.RoleAdmin, a.createServerModel))
	mux.Handle("DELETE /api/models/servers/{id}", a.require(auth.RoleAdmin, a.deleteServerModel))
	mux.Handle("POST /api/models/switches", a.require(auth.RoleAdmin, a.createSwitchModel))
	mux.Handle("DELETE /api/models/switches/{id}", a.require(auth.RoleAdmin, a.deleteSwitchModel))
	// Đổi hàng loạt: server cần Vận hành, switch cần Quản trị. Xem trước cũng chạy trên kết nối ghi.
	mux.Handle("POST /api/servers/bulk/preview", a.require(auth.RoleOperator, a.previewServerBulk))
	mux.Handle("POST /api/servers/bulk", a.require(auth.RoleOperator, a.serverBulk))
	mux.Handle("POST /api/switches/bulk/preview", a.require(auth.RoleAdmin, a.previewSwitchBulk))
	mux.Handle("POST /api/switches/bulk", a.require(auth.RoleAdmin, a.switchBulk))
	mux.Handle("GET /api/models/servers", a.require(auth.RoleViewer, a.serverModels))
	mux.Handle("GET /api/models/switches", a.require(auth.RoleViewer, a.switchModels))
	// Xem trước tác động cũng cần Quản trị: dùng kết nối ghi (transaction rồi rollback).
	mux.Handle("POST /api/models/servers/{id}/preview", a.require(auth.RoleAdmin, a.previewServerModel))
	mux.Handle("PUT /api/models/servers/{id}", a.require(auth.RoleAdmin, a.updateServerModel))
	mux.Handle("POST /api/models/switches/{id}/preview", a.require(auth.RoleAdmin, a.previewSwitchModel))
	mux.Handle("PUT /api/models/switches/{id}", a.require(auth.RoleAdmin, a.updateSwitchModel))
	mux.Handle("GET /api/switches/{id}/ports", a.require(auth.RoleViewer, a.switchPorts))
	mux.Handle("GET /api/servers/{id}", a.require(auth.RoleViewer, a.serverDetail))
	mux.Handle("GET /api/servers/{id}/ip-options", a.require(auth.RoleViewer, a.ipOptions))
	mux.Handle("POST /api/servers/{id}/connections", a.require(auth.RoleOperator, a.connect))
	mux.Handle("DELETE /api/servers/{id}/connections/{portId}", a.require(auth.RoleOperator, a.disconnect))
	mux.Handle("PUT /api/servers/{id}/connections/{portId}/fault", a.require(auth.RoleOperator, a.cableFault))
	mux.Handle("POST /api/servers/{id}/ips", a.require(auth.RoleOperator, a.assignIPs))
	mux.Handle("DELETE /api/servers/{id}/ips/{ipId}", a.require(auth.RoleOperator, a.releaseIP))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Không tìm thấy")
	})
	mux.HandleFunc("GET /healthz", a.held(a.healthz))
}

type ctxKey struct{}

// UserFrom lấy người dùng đã xác thực từ context.
func UserFrom(ctx context.Context) (auth.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(auth.User)
	return u, ok
}

// require bọc handler: bắt buộc đăng nhập và role tối thiểu.
// Giữ DB.Hold() suốt request để restore không thay DB giữa chừng.
func (a *API) require(min auth.Role, h http.HandlerFunc) http.Handler {
	return a.auth(min, true, h)
}

// requireUnheld giống require nhưng nhả DB.Hold() sau khi xác thực: dùng cho restore (tự thay DB).
func (a *API) requireUnheld(min auth.Role, h http.HandlerFunc) http.Handler {
	return a.auth(min, false, h)
}

func (a *API) auth(min auth.Role, hold bool, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !isJSON(r) && !isUpload(r) {
			writeError(w, http.StatusUnsupportedMediaType, "Yêu cầu phải là JSON")
			return
		}
		c, err := r.Cookie(CookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Chưa đăng nhập")
			return
		}
		release := a.DB.Hold()
		u, err := a.Auth.Authenticate(r.Context(), c.Value)
		if !hold {
			release()
			release = func() {}
		}
		defer release()
		if errors.Is(err, auth.ErrNoSession) {
			a.clearCookie(w)
			writeError(w, http.StatusUnauthorized, "Phiên đăng nhập đã hết hạn, vui lòng đăng nhập lại")
			return
		}
		if err != nil {
			a.internal(w, r, err)
			return
		}
		if !u.Role.AtLeast(min) {
			writeError(w, http.StatusForbidden, "Bạn không có quyền thực hiện thao tác này")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// held bọc handler không cần đăng nhập (login, logout, healthz) bằng DB.Hold().
func (a *API) held(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer a.DB.Hold()()
		h(w, r)
	}
}

// isJSON: các request ghi phải gửi Content-Type JSON. Trình duyệt không cho
// form của trang khác gửi kiểu này mà không qua CORS, nên đây là lớp chống CSRF
// (cùng với cookie SameSite=Lax).
func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Yêu cầu phải là JSON")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi lên không hợp lệ")
		return
	}
	u, token, exp, err := a.Auth.Login(r.Context(), body.Username, body.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		a.Log.Info("đăng nhập thất bại", "username", body.Username, "ip", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "Sai tên đăng nhập hoặc mật khẩu")
		return
	}
	if err != nil {
		a.internal(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		Secure:   a.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	a.Log.Info("đăng nhập", "username", u.Username)
	writeJSON(w, http.StatusOK, u)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Yêu cầu phải là JSON")
		return
	}
	if c, err := r.Cookie(CookieName); err == nil {
		if err := a.Auth.Logout(r.Context(), c.Value); err != nil {
			a.internal(w, r, err)
			return
		}
	}
	a.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	writeJSON(w, http.StatusOK, u)
}

func (a *API) servers(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListServers(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) switches(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListSwitches(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) racks(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListRacks(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) ranges(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListRanges(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) healthz(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.R.PingContext(r.Context()); err != nil {
		http.Error(w, "db", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}

func (a *API) internal(w http.ResponseWriter, r *http.Request, err error) {
	a.Log.Error("lỗi xử lý request", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "Lỗi hệ thống, vui lòng thử lại")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// UploadPath là route duy nhất nhận file nhị phân (restore từ file DB tải lên).
const UploadPath = "/api/backup/restore-upload"

// isUpload: tải file lên route restore. Bắt buộc header tùy biến X-Servermngt-Confirm:
// trình duyệt không cho trang khác gửi header này mà không qua CORS preflight (chống CSRF như isJSON).
func isUpload(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/octet-stream" && r.URL.Path == UploadPath &&
		r.Header.Get("X-Servermngt-Confirm") != ""
}
