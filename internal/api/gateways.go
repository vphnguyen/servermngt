package api

import (
	"context"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// Gateway của subnet (nhiều gateway / subnet) và cài đặt số IP đầu làm gateway khi tạo subnet mới.
func (a *API) registerGateways(mux *http.ServeMux) {
	mux.Handle("POST /api/ranges/{id}/gateways", a.require(auth.RoleOperator, a.addGateway))
	mux.Handle("DELETE /api/ranges/{id}/gateways", a.require(auth.RoleOperator, a.removeGateway))
	mux.Handle("GET /api/settings/gateway-default", a.require(auth.RoleViewer, a.gatewayDefault))
	mux.Handle("PUT /api/settings/gateway-default", a.require(auth.RoleAdmin, a.setGatewayDefault))
}

func (a *API) addGateway(w http.ResponseWriter, r *http.Request) {
	a.gatewayWrite(w, r, domain.AddGateway)
}

func (a *API) removeGateway(w http.ResponseWriter, r *http.Request) {
	a.gatewayWrite(w, r, domain.RemoveGateway)
}

// gatewayWrite: body {"address": "..."} → {"gateway": "danh sách mới"}.
func (a *API) gatewayWrite(w http.ResponseWriter, r *http.Request,
	fn func(context.Context, *db.DB, audit.Actor, int64, string) (string, error)) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Address string `json:"address"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	gw, err := fn(r.Context(), a.DB, actorOf(r), id, req.Address)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"gateway": gw})
}

func (a *API) gatewayDefault(w http.ResponseWriter, r *http.Request) {
	n, err := domain.GetGatewayDefault(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n, "max": domain.MaxGatewayCount})
}

func (a *API) setGatewayDefault(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Count int `json:"count"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	n, err := domain.SetGatewayDefault(r.Context(), a.DB, actorOf(r), req.Count)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n, "max": domain.MaxGatewayCount})
}
