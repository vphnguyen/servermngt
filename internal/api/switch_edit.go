package api

import (
	"context"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// registerSwitchEdit: xem / sửa tên + vị trí / xóa một switch (Quản trị, như thêm switch).
func (a *API) registerSwitchEdit(mux *http.ServeMux) {
	mux.Handle("GET /api/switches/{id}", a.require(auth.RoleViewer, a.switchDetail))
	mux.Handle("POST /api/switches/{id}/preview", a.require(auth.RoleAdmin, a.switchEditHandler(domain.PreviewUpdateSwitch)))
	mux.Handle("PUT /api/switches/{id}", a.require(auth.RoleAdmin, a.switchEditHandler(domain.UpdateSwitch)))
	mux.Handle("DELETE /api/switches/{id}", a.require(auth.RoleAdmin, a.deleteSwitch))
}

func (a *API) switchDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s, err := domain.GetSwitch(r.Context(), a.DB.R, id)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *API) switchEditHandler(fn func(context.Context, *db.DB, audit.Actor, int64, domain.SwitchEdit) (domain.PlaceImpact, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req domain.SwitchEdit
		if !decodeJSON(w, r, &req) {
			return
		}
		imp, err := fn(r.Context(), a.DB, actorOf(r), id, req)
		if err != nil {
			a.domainError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, imp)
	}
}

func (a *API) deleteSwitch(w http.ResponseWriter, r *http.Request) {
	remove(a, w, r, domain.DeleteSwitch)
}

// registerServerEdit: đổi serial (Vận hành, như sửa server), xóa hẳn server (Quản trị).
func (a *API) registerServerEdit(mux *http.ServeMux) {
	mux.Handle("PUT /api/servers/{id}/serial", a.require(auth.RoleOperator, a.renameServer))
	mux.Handle("DELETE /api/servers/{id}", a.require(auth.RoleAdmin, a.deleteServer))
}

func (a *API) renameServer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Serial string `json:"serial"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.RenameServer(r.Context(), a.DB, actorOf(r), id, req.Serial); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteServer(w http.ResponseWriter, r *http.Request) {
	remove(a, w, r, domain.DeleteServer)
}
