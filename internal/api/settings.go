package api

import (
	"net/http"

	"github.com/vphnguyen/servermngt/internal/domain"
	"github.com/vphnguyen/servermngt/internal/version"
)

func (a *API) sites(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListSites(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) updateSite(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.SiteUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateSite(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) updateBuilding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req domain.BuildingUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := domain.UpdateBuilding(r.Context(), a.DB, actorOf(r), id, req); err != nil {
		a.domainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) serverModels(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListServerModels(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) switchModels(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.ListSwitchModels(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// modelWrite xử lý chung preview / lưu model: trả về tác động (ModelImpact).
func modelWrite[T any](a *API, w http.ResponseWriter, r *http.Request,
	fn func(id int64, req T) (domain.ModelImpact, error)) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req T
	if !decodeJSON(w, r, &req) {
		return
	}
	imp, err := fn(id, req)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, imp)
}

func (a *API) previewServerModel(w http.ResponseWriter, r *http.Request) {
	modelWrite(a, w, r, func(id int64, req domain.ServerModelUpdate) (domain.ModelImpact, error) {
		return domain.PreviewServerModel(r.Context(), a.DB, id, req)
	})
}

func (a *API) updateServerModel(w http.ResponseWriter, r *http.Request) {
	modelWrite(a, w, r, func(id int64, req domain.ServerModelUpdate) (domain.ModelImpact, error) {
		return domain.UpdateServerModel(r.Context(), a.DB, actorOf(r), id, req)
	})
}

func (a *API) previewSwitchModel(w http.ResponseWriter, r *http.Request) {
	modelWrite(a, w, r, func(id int64, req domain.SwitchModelUpdate) (domain.ModelImpact, error) {
		return domain.PreviewSwitchModel(r.Context(), a.DB, id, req)
	})
}

func (a *API) updateSwitchModel(w http.ResponseWriter, r *http.Request) {
	modelWrite(a, w, r, func(id int64, req domain.SwitchModelUpdate) (domain.ModelImpact, error) {
		return domain.UpdateSwitchModel(r.Context(), a.DB, actorOf(r), id, req)
	})
}

// appName: tên hệ thống, không cần đăng nhập (trang đăng nhập cũng hiện tên).
func (a *API) appName(w http.ResponseWriter, r *http.Request) {
	name, err := domain.GetAppName(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

// appVersion trả version của binary đang chạy (không cần đăng nhập: trang đăng nhập cũng hiện).
func (a *API) appVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": version.Get()})
}

func (a *API) setAppName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name, err := domain.SetAppName(r.Context(), a.DB, actorOf(r), req.Name)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}
