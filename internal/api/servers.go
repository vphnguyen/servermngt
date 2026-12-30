package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/domain"
)

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Không tìm thấy")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi lên không hợp lệ")
		return false
	}
	return true
}

func actorOf(r *http.Request) audit.Actor {
	u, _ := UserFrom(r.Context())
	id := u.ID
	return audit.Actor{UserID: &id, Name: u.Username}
}

// domainError: RuleError → 409 kèm thông báo; ErrNotFound → 404; còn lại → 500.
func (a *API) domainError(w http.ResponseWriter, r *http.Request, err error) {
	var re *domain.RuleError
	switch {
	case errors.As(err, &re):
		writeError(w, http.StatusConflict, re.Msg)
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "Không tìm thấy")
	default:
		a.internal(w, r, err)
	}
}

func (a *API) serverDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	srv, err := domain.GetServer(r.Context(), a.DB.R, id)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, srv)
}

func (a *API) ipOptions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	opts, err := domain.IPOptionsFor(r.Context(), a.DB.R, id)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

func (a *API) switchPorts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ports, err := domain.ListSwitchPorts(r.Context(), a.DB.R, id)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ports)
}

func (a *API) connect(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.ConnectRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.Connect(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cableFault đánh dấu / bỏ đánh dấu dây lỗi; đánh dấu thì tự tạo mục cần chuẩn hóa.
func (a *API) cableFault(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	portID, ok := pathID(w, r, "portId")
	if !ok {
		return
	}
	var req domain.CableFaultRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	issueID, err := domain.SetCableFault(r.Context(), a.DB, actorOf(r), id, portID, req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issueId": issueID})
}

func (a *API) disconnect(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	portID, ok := pathID(w, r, "portId")
	if !ok {
		return
	}
	if err := domain.Disconnect(r.Context(), a.DB, actorOf(r), id, portID); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) assignIPs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.AssignRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	addrs, err := domain.AssignIPs(r.Context(), a.DB, actorOf(r), id, req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"addresses": addrs})
}

func (a *API) releaseIP(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ipID, ok := pathID(w, r, "ipId")
	if !ok {
		return
	}
	if err := domain.ReleaseIP(r.Context(), a.DB, actorOf(r), id, ipID); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
