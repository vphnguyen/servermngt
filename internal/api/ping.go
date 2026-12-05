package api

import (
	"errors"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/ping"
)

func (a *API) registerPing(mux *http.ServeMux) {
	mux.Handle("GET /api/ping/status", a.require(auth.RoleViewer, a.pingStatus))
	mux.Handle("PUT /api/ping/config", a.require(auth.RoleAdmin, a.pingSaveConfig))
	mux.Handle("POST /api/ping/run", a.require(auth.RoleOperator, a.pingRun))
}

func (a *API) pingService(w http.ResponseWriter) *ping.Service {
	if a.Ping == nil {
		writeError(w, http.StatusServiceUnavailable, "Chức năng ping chưa bật trên máy chủ")
	}
	return a.Ping
}

func (a *API) pingStatus(w http.ResponseWriter, r *http.Request) {
	s := a.pingService(w)
	if s == nil {
		return
	}
	st, err := s.Status(r.Context())
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) pingSaveConfig(w http.ResponseWriter, r *http.Request) {
	var cfg ping.Config
	if !decodeJSON(w, r, &cfg) {
		return
	}
	if err := ping.SaveConfig(r.Context(), a.DB, actorOf(r), cfg); err != nil {
		var re *ping.RuleError
		if errors.As(err, &re) {
			writeError(w, http.StatusConflict, re.Msg)
			return
		}
		a.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) pingRun(w http.ResponseWriter, r *http.Request) {
	s := a.pingService(w)
	if s == nil {
		return
	}
	started, err := s.RunNow(r.Context())
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"started": started})
}
