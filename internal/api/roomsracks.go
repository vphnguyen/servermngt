package api

import (
	"context"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// registerRoomsRacks: quản lý DC/Hall và rack ở Settings. Ghi chỉ role Quản trị.
func (a *API) registerRoomsRacks(mux *http.ServeMux) {
	mux.Handle("GET /api/rooms", a.require(auth.RoleViewer, a.listRooms))
	mux.Handle("POST /api/rooms", a.require(auth.RoleAdmin, a.createRoom))
	mux.Handle("PUT /api/rooms/{id}", a.require(auth.RoleAdmin, a.updateRoom))
	mux.Handle("DELETE /api/rooms/{id}", a.require(auth.RoleAdmin, a.deleteRoom))
	mux.Handle("GET /api/rack-list", a.require(auth.RoleViewer, a.listRackRows))
	mux.Handle("POST /api/racks/bulk", a.require(auth.RoleAdmin, a.createRacks))
	mux.Handle("PUT /api/racks/{id}", a.require(auth.RoleAdmin, a.updateRack))
	mux.Handle("DELETE /api/racks/{id}", a.require(auth.RoleAdmin, a.deleteRack))
}

// update xử lý chung "sửa" theo {id}: đọc JSON, gọi fn, trả 204.
func update[T any](a *API, w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, int64, T) error) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req T
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := fn(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listRooms(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListRooms(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) listRackRows(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListRackRows(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) createRoom(w http.ResponseWriter, r *http.Request) { create(a, w, r, domain.CreateRoom) }
func (a *API) updateRoom(w http.ResponseWriter, r *http.Request) { update(a, w, r, domain.UpdateRoom) }
func (a *API) deleteRoom(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteRoom) }
func (a *API) updateRack(w http.ResponseWriter, r *http.Request) { update(a, w, r, domain.UpdateRack) }
func (a *API) deleteRack(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteRack) }

func (a *API) createRacks(w http.ResponseWriter, r *http.Request) {
	var req domain.RackBulkCreate
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := domain.CreateRacks(r.Context(), a.DB, actorOf(r), req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}
