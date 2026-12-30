package api

import (
	"context"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// registerOps: thêm / chuyển / khôi phục server, lỗ switch "không dùng", zone, lưới IP, mục cần chuẩn hóa.
func (a *API) registerOps(mux *http.ServeMux) {
	// Xem trước cũng chạy trên kết nối ghi (transaction rồi rollback) nên cần cùng quyền với lưu.
	mux.Handle("POST /api/servers/preview", a.require(auth.RoleOperator, a.previewCreateServer))
	mux.Handle("POST /api/servers", a.require(auth.RoleOperator, a.createServer))
	mux.Handle("POST /api/servers/{id}/move/preview", a.require(auth.RoleOperator, a.placeHandler(domain.PreviewMoveServer)))
	mux.Handle("POST /api/servers/{id}/move", a.require(auth.RoleOperator, a.placeHandler(domain.MoveServer)))
	mux.Handle("POST /api/servers/{id}/restore/preview", a.require(auth.RoleOperator, a.placeHandler(domain.PreviewRestoreServer)))
	mux.Handle("POST /api/servers/{id}/restore", a.require(auth.RoleOperator, a.placeHandler(domain.RestoreServer)))

	mux.Handle("PUT /api/switches/{id}/ports/{portId}", a.require(auth.RoleAdmin, a.setPortUnusable))

	mux.Handle("GET /api/zones", a.require(auth.RoleViewer, a.zones))
	mux.Handle("POST /api/zones", a.require(auth.RoleOperator, a.createZone))
	mux.Handle("PUT /api/zones/{id}", a.require(auth.RoleOperator, a.updateZone))
	mux.Handle("DELETE /api/zones/{id}", a.require(auth.RoleOperator, a.deleteZone))

	mux.Handle("GET /api/ranges/{id}/ips", a.require(auth.RoleViewer, a.rangeIPs))

	mux.Handle("GET /api/issues", a.require(auth.RoleViewer, a.issues))
	mux.Handle("GET /api/issues/mine", a.require(auth.RoleViewer, a.myIssues))
	mux.Handle("GET /api/users/names", a.require(auth.RoleOperator, a.userNames))
	mux.Handle("POST /api/issues", a.require(auth.RoleOperator, a.createIssue))
	mux.Handle("PUT /api/issues/{id}", a.require(auth.RoleOperator, a.resolveIssue))
	mux.Handle("PUT /api/issues/{id}/edit", a.require(auth.RoleOperator, a.updateIssue))
}

func (a *API) createIssue(w http.ResponseWriter, r *http.Request) {
	var body domain.IssueCreate
	if !decodeJSON(w, r, &body) {
		return
	}
	it, err := domain.CreateIssue(r.Context(), a.DB, actorOf(r), body)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, it)
}

func (a *API) previewCreateServer(w http.ResponseWriter, r *http.Request) {
	a.createOrPreview(w, r, domain.PreviewCreateServer, http.StatusOK)
}

func (a *API) createServer(w http.ResponseWriter, r *http.Request) {
	a.createOrPreview(w, r, domain.CreateServer, http.StatusCreated)
}

func (a *API) createOrPreview(w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, domain.ServerCreate) (domain.PlaceImpact, error), status int) {
	var req domain.ServerCreate
	if !decodeJSON(w, r, &req) {
		return
	}
	imp, err := fn(r.Context(), a.DB, actorOf(r), req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, status, imp)
}

func (a *API) placeHandler(fn func(context.Context, *db.DB, audit.Actor, int64, domain.Placement) (domain.PlaceImpact, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var p domain.Placement
		if !decodeJSON(w, r, &p) {
			return
		}
		imp, err := fn(r.Context(), a.DB, actorOf(r), id, p)
		if err != nil {
			a.domainError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, imp)
	}
}

func (a *API) setPortUnusable(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	portID, ok := pathID(w, r, "portId")
	if !ok {
		return
	}
	var req domain.PortUnusableRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.SetPortUnusable(r.Context(), a.DB, actorOf(r), id, portID, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) zones(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListZones(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) createZone(w http.ResponseWriter, r *http.Request) { create(a, w, r, domain.CreateZone) }
func (a *API) deleteZone(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteZone) }

func (a *API) updateZone(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.ZoneSave
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateZone(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) rangeIPs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	out, err := domain.GetRangeIPs(r.Context(), a.DB.R, id)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// myIssues: mục chưa xử lý giao cho người đang đăng nhập (popup ở Tổng quan).
func (a *API) myIssues(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	rows, err := domain.ListMyIssues(r.Context(), a.DB.R, u.ID)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// userNames: id + tên người dùng để chọn người được giao mục cần chuẩn hóa (Vận hành).
func (a *API) userNames(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListUserNames(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) issues(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListIssues(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// updateIssue sửa nội dung + người được giao của một mục (Vận hành; Xem không giao được việc).
func (a *API) updateIssue(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body domain.IssueCreate
	if !decodeJSON(w, r, &body) {
		return
	}
	it, err := domain.UpdateIssue(r.Context(), a.DB, actorOf(r), id, body)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (a *API) resolveIssue(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Resolved bool `json:"resolved"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := domain.ResolveIssue(r.Context(), a.DB, actorOf(r), id, body.Resolved); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
