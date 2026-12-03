package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/db"
	"github.com/vphnguyen/servermngt/internal/domain"
)

// registerCreate: thêm switch (Quản trị, như sửa switch), thêm / sửa subnet trên web (Vận hành, như import Excel).
func (a *API) registerCreate(mux *http.ServeMux) {
	mux.Handle("POST /api/switches/preview", a.require(auth.RoleAdmin, a.switchCreateHandler(domain.PreviewCreateSwitch, http.StatusOK)))
	mux.Handle("POST /api/switches", a.require(auth.RoleAdmin, a.switchCreateHandler(domain.CreateSwitch, http.StatusCreated)))
	mux.Handle("POST /api/ranges/save/preview", a.require(auth.RoleOperator, a.rangeSaveHandler(domain.PreviewSaveRanges)))
	mux.Handle("POST /api/ranges/save", a.require(auth.RoleOperator, a.rangeSaveHandler(domain.SaveRanges)))
}

func (a *API) switchCreateHandler(fn func(context.Context, *db.DB, audit.Actor, domain.SwitchCreate) (domain.PlaceImpact, error), status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.SwitchCreate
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
}

// rangeSaveHandler nhận {"rows": [...]} cùng dạng dòng sheet Range; lỗi theo dòng trả kèm kết quả (409).
func (a *API) rangeSaveHandler(fn func(context.Context, *db.DB, audit.Actor, []domain.ImportRange) (domain.ImportResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Rows []domain.ImportRange `json:"rows"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		for i := range req.Rows {
			req.Rows[i].Row = i + 1
		}
		res, err := fn(r.Context(), a.DB, actorOf(r), req.Rows)
		var re *domain.RuleError
		if errors.As(err, &re) && len(res.Rows) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": re.Msg, "result": res})
			return
		}
		if err != nil {
			a.domainError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

// registerVLANs: danh mục VLAN (xem Viewer, sửa Vận hành).
func (a *API) registerVLANs(mux *http.ServeMux) {
	mux.Handle("GET /api/vlans", a.require(auth.RoleViewer, a.vlans))
	mux.Handle("POST /api/vlans", a.require(auth.RoleOperator, a.createVLAN))
	mux.Handle("PUT /api/vlans/{id}", a.require(auth.RoleOperator, a.updateVLAN))
	mux.Handle("DELETE /api/vlans/{id}", a.require(auth.RoleOperator, a.deleteVLAN))
}

func (a *API) vlans(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListVLANs(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) createVLAN(w http.ResponseWriter, r *http.Request) { create(a, w, r, domain.CreateVLAN) }
func (a *API) deleteVLAN(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteVLAN) }

func (a *API) updateVLAN(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.VLANSave
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateVLAN(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// registerIPs: IP không gắn server (thêm / sửa / xóa) và sửa thông tin IP của server. Vận hành trở lên.
func (a *API) registerIPs(mux *http.ServeMux) {
	mux.Handle("POST /api/ranges/{id}/ips", a.require(auth.RoleOperator, a.createIP))
	mux.Handle("PUT /api/ips/{id}", a.require(auth.RoleOperator, a.updateIP))
	mux.Handle("DELETE /api/ips/{id}", a.require(auth.RoleOperator, a.deleteIP))
}

func (a *API) createIP(w http.ResponseWriter, r *http.Request) {
	rangeID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.IPSave
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := domain.CreateIP(r.Context(), a.DB, actorOf(r), rangeID, req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (a *API) updateIP(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.IPSave
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateIP(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteIP(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteIP) }

// registerRacks: ghi đè ngưỡng công suất rack (Quản trị).
func (a *API) registerRacks(mux *http.ServeMux) {
	mux.Handle("GET /api/locations", a.require(auth.RoleViewer, a.locations))
	mux.Handle("PUT /api/racks/{id}/power-limit", a.require(auth.RoleAdmin, a.setRackPowerLimit))
}

func (a *API) setRackPowerLimit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		LimitW float64 `json:"limitW"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.SetRackPowerLimit(r.Context(), a.DB, actorOf(r), id, req.LimitW); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) locations(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListLocations(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// registerSubnetOps: tìm subnet trống (Xem), chia / đổi mask (Vận hành), xóa kèm subnet con + IP (Quản trị).
func (a *API) registerSubnetOps(mux *http.ServeMux) {
	mux.Handle("POST /api/ranges/find", a.require(auth.RoleViewer, a.findSubnets))
	mux.Handle("POST /api/ranges/{id}/split/preview", a.require(auth.RoleOperator, a.splitRange(domain.PreviewSplitRange)))
	mux.Handle("POST /api/ranges/{id}/split", a.require(auth.RoleOperator, a.splitRange(domain.SplitRange)))
	mux.Handle("POST /api/ranges/{id}/resize/preview", a.require(auth.RoleOperator, a.resizeRange(domain.PreviewResizeRange)))
	mux.Handle("POST /api/ranges/{id}/resize", a.require(auth.RoleOperator, a.resizeRange(domain.ResizeRange)))
	mux.Handle("POST /api/ranges/{id}/delete/preview", a.require(auth.RoleAdmin, a.deleteRange(domain.PreviewDeleteRange)))
	mux.Handle("DELETE /api/ranges/{id}", a.require(auth.RoleAdmin, a.deleteRange(domain.DeleteRange)))
}

func (a *API) findSubnets(w http.ResponseWriter, r *http.Request) {
	var req domain.FindSubnetReq
	if !decodeJSON(w, r, &req) {
		return
	}
	out, err := domain.FindFreeSubnets(r.Context(), a.DB.R, req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// subnetOpResult trả kết quả; bị chặn khi lưu → 409 kèm kết quả để hiện lý do.
func (a *API) subnetOpResult(w http.ResponseWriter, r *http.Request, res domain.SubnetOpResult, err error) {
	if err != nil {
		var re *domain.RuleError
		if errors.As(err, &re) && len(res.Blocks) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) splitRange(fn func(context.Context, *db.DB, audit.Actor, int64, domain.SplitReq) (domain.SubnetOpResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req domain.SplitReq
		if !decodeJSON(w, r, &req) {
			return
		}
		res, err := fn(r.Context(), a.DB, actorOf(r), id, req)
		a.subnetOpResult(w, r, res, err)
	}
}

func (a *API) resizeRange(fn func(context.Context, *db.DB, audit.Actor, int64, domain.ResizeReq) (domain.SubnetOpResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req domain.ResizeReq
		if !decodeJSON(w, r, &req) {
			return
		}
		res, err := fn(r.Context(), a.DB, actorOf(r), id, req)
		a.subnetOpResult(w, r, res, err)
	}
}

func (a *API) deleteRange(fn func(context.Context, *db.DB, audit.Actor, int64) (domain.SubnetOpResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		res, err := fn(r.Context(), a.DB, actorOf(r), id)
		a.subnetOpResult(w, r, res, err)
	}
}

func (a *API) createCluster(w http.ResponseWriter, r *http.Request) { create(a, w, r, domain.CreateCluster) }
func (a *API) deleteCluster(w http.ResponseWriter, r *http.Request) { remove(a, w, r, domain.DeleteCluster) }

func (a *API) updateCluster(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.ClusterSave
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateCluster(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
