package api

import (
	"context"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// create xử lý chung "thêm": đọc JSON, gọi fn, trả 201 {id}.
func create[T any](a *API, w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, T) (int64, error)) {
	var req T
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := fn(r.Context(), a.DB, actorOf(r), req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// remove xử lý chung "xóa" theo {id}: trả 204.
func remove(a *API, w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, int64) error) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := fn(r.Context(), a.DB, actorOf(r), id); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// bulk xử lý chung đổi hàng loạt / xem trước: trả tác động.
func bulk[T any](a *API, w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, T) (domain.BulkImpact, error)) {
	var req T
	if !decodeJSON(w, r, &req) {
		return
	}
	imp, err := fn(r.Context(), a.DB, actorOf(r), req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, imp)
}

func (a *API) createSite(w http.ResponseWriter, r *http.Request) { create(a, w, r, domain.CreateSite) }
func (a *API) deleteSite(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteSite) }
func (a *API) createBuilding(w http.ResponseWriter, r *http.Request) {
	create(a, w, r, domain.CreateBuilding)
}
func (a *API) deleteBuilding(w http.ResponseWriter, r *http.Request) {
	remove(a, w, r, domain.DeleteBuilding)
}
func (a *API) createServerModel(w http.ResponseWriter, r *http.Request) {
	create(a, w, r, domain.CreateServerModel)
}
func (a *API) deleteServerModel(w http.ResponseWriter, r *http.Request) {
	remove(a, w, r, domain.DeleteServerModel)
}
func (a *API) createSwitchModel(w http.ResponseWriter, r *http.Request) {
	create(a, w, r, domain.CreateSwitchModel)
}
func (a *API) deleteSwitchModel(w http.ResponseWriter, r *http.Request) {
	remove(a, w, r, domain.DeleteSwitchModel)
}
func (a *API) previewServerBulk(w http.ResponseWriter, r *http.Request) {
	bulk(a, w, r, domain.PreviewServerBulk)
}
func (a *API) serverBulk(w http.ResponseWriter, r *http.Request) { bulk(a, w, r, domain.ServerBulk) }
func (a *API) previewSwitchBulk(w http.ResponseWriter, r *http.Request) {
	bulk(a, w, r, domain.PreviewSwitchBulk)
}
func (a *API) switchBulk(w http.ResponseWriter, r *http.Request) { bulk(a, w, r, domain.SwitchBulk) }

func (a *API) clusters(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListClusters(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
