package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/vphnguyen/servermngt/internal/auth"
	"github.com/vphnguyen/servermngt/internal/backup"
	"github.com/vphnguyen/servermngt/internal/domain"
	"github.com/vphnguyen/servermngt/internal/xlsx"
)

// registerAdmin: Tổng quan, Lịch sử, Người dùng, Import Excel, Backup.
func (a *API) registerAdmin(mux *http.ServeMux) {
	mux.Handle("GET /api/overview", a.require(auth.RoleViewer, a.overview))
	mux.Handle("GET /api/history", a.require(auth.RoleViewer, a.history))
	mux.Handle("POST /api/history/delete", a.require(auth.RoleAdmin, a.deleteHistory))

	mux.Handle("GET /api/users", a.require(auth.RoleAdmin, a.users))
	mux.Handle("POST /api/users", a.require(auth.RoleAdmin, a.createUser))
	mux.Handle("PUT /api/users/{id}", a.require(auth.RoleAdmin, a.updateUser))
	mux.Handle("DELETE /api/users/{id}", a.require(auth.RoleAdmin, a.deleteUser))
	mux.Handle("POST /api/users/{id}/password", a.require(auth.RoleAdmin, a.resetPassword))

	// Template tải được với mọi role (chỉ đọc); import cần Vận hành (sheet Range cần Quản trị).
	mux.Handle("GET /api/import/template", a.require(auth.RoleViewer, a.importTemplate))
	// Xuất Excel bảng đang hiện trên web (trình duyệt gửi nội dung ô), mọi role.
	mux.Handle("POST /api/export/xlsx", a.require(auth.RoleViewer, a.exportTable))
	mux.Handle("POST /api/import/preview", a.require(auth.RoleOperator, a.importPreview))
	mux.Handle("POST /api/import", a.require(auth.RoleOperator, a.importApply))

	mux.Handle("GET /api/backup", a.require(auth.RoleAdmin, a.backupStatus))
	mux.Handle("PUT /api/backup/config", a.require(auth.RoleAdmin, a.backupConfig))
	mux.Handle("POST /api/backup/test", a.require(auth.RoleAdmin, a.backupTest))
	mux.Handle("GET /api/backup/list", a.require(auth.RoleAdmin, a.backupList))
	mux.Handle("POST /api/backup/run", a.require(auth.RoleAdmin, a.backupRun))
	mux.Handle("GET /api/backup/download", a.require(auth.RoleAdmin, a.backupDownload))
	mux.Handle("POST /api/backup/delete", a.require(auth.RoleAdmin, a.backupDelete))
	mux.Handle("POST /api/backup/restore", a.requireUnheld(auth.RoleAdmin, a.backupRestore))
	mux.Handle("POST "+UploadPath, a.requireUnheld(auth.RoleAdmin, a.backupRestoreUpload))
}

// ---------- Tổng quan, lịch sử ----------

func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	ov, err := domain.GetOverview(r.Context(), a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	f, ok := historyFilter(w, r)
	if !ok {
		return
	}
	page, err := domain.ListHistory(r.Context(), a.DB.R, f)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// deleteHistory xóa lịch sử (Quản trị): body {ids} = các dòng đã tick, hoặc {all: true} = mọi dòng
// khớp bộ lọc trên query string (cùng tham số với GET /api/history).
func (a *API) deleteHistory(w http.ResponseWriter, r *http.Request) {
	f, ok := historyFilter(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	n, err := domain.DeleteHistory(r.Context(), a.DB, actorOf(r), domain.HistoryDelete{IDs: body.IDs, All: body.All, Filter: f})
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": n})
}

// maxFilterValues giới hạn số giá trị của một bộ lọc chọn nhiều (?type=a&type=b...).
const maxFilterValues = 100

// historyFilter đọc bộ lọc lịch sử từ query string.
func historyFilter(w http.ResponseWriter, r *http.Request) (domain.HistoryFilter, bool) {
	q := r.URL.Query()
	f := domain.HistoryFilter{
		ObjectTypes: nonEmpty(q["type"]),
		Actors:      nonEmpty(q["actor"]),
		Query:       q.Get("q"),
	}
	if len(f.ObjectTypes) > maxFilterValues || len(f.Actors) > maxFilterValues {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Mỗi bộ lọc chọn tối đa %d giá trị", maxFilterValues))
		return f, false
	}
	// from/to là ngày theo giờ của người xem; tz = số phút lệch so với UTC (UTC+7 → 420).
	tz, _ := strconv.Atoi(q.Get("tz"))
	if tz < -14*60 || tz > 14*60 {
		tz = 0
	}
	loc := time.FixedZone("", tz*60)
	for _, p := range []struct {
		val  string
		dst  *string
		plus time.Duration
	}{{q.Get("from"), &f.From, 0}, {q.Get("to"), &f.To, 24*time.Hour - time.Second}} {
		if p.val == "" {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", p.val, loc)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Ngày phải dạng YYYY-MM-DD")
			return f, false
		}
		*p.dst = day.Add(p.plus).UTC().Format("2006-01-02 15:04:05")
	}
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	return f, true
}

// ---------- Người dùng ----------

// authError: lỗi nhập liệu của auth → 409 kèm thông báo tiếng Việt.
func (a *API) authError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "Không có người dùng này")
	case errors.Is(err, auth.ErrUserExists), errors.Is(err, auth.ErrWeakPassword), errors.Is(err, auth.ErrInvalidUser),
		errors.Is(err, auth.ErrSelfChange), errors.Is(err, auth.ErrLastAdmin), errors.Is(err, auth.ErrSelfDelete):
		msg := err.Error()
		writeError(w, http.StatusConflict, strings.ToUpper(msg[:1])+msg[1:])
	default:
		a.internal(w, r, err)
	}
}

func (a *API) users(w http.ResponseWriter, r *http.Request) {
	list, err := a.Auth.ListUsers(r.Context())
	if err != nil {
		a.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	role, ok := auth.ParseRole(body.Role)
	if !ok {
		writeError(w, http.StatusConflict, "Role không hợp lệ")
		return
	}
	u, err := a.Auth.CreateUser(r.Context(), actorOf(r), body.Username, body.Password, role)
	if err != nil {
		a.authError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (a *API) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body auth.UserUpdate
	if !decodeJSON(w, r, &body) {
		return
	}
	u, err := a.Auth.UpdateUser(r.Context(), actorOf(r), id, body)
	if err != nil {
		a.authError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// deleteUser xóa tài khoản, lịch sử của người đó vẫn giữ (xem auth.DeleteUser).
func (a *API) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.Auth.DeleteUser(r.Context(), actorOf(r), id); err != nil {
		a.authError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if _, err := a.Auth.SetPasswordByID(r.Context(), actorOf(r), id, body.Password); err != nil {
		a.authError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Import Excel ----------

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func (a *API) importTemplate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cat, err := domain.LoadTemplateCatalog(ctx, a.DB.R)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	var data xlsx.TemplateData
	name := "servermngt-template.xlsx"
	if r.URL.Query().Get("data") == "1" {
		if data.Servers, err = domain.ListServers(ctx, a.DB.R); err != nil {
			a.internal(w, r, err)
			return
		}
		if data.Ranges, err = domain.ListRanges(ctx, a.DB.R); err != nil {
			a.internal(w, r, err)
			return
		}
		if data.Extra, err = domain.ExportSheets(ctx, a.DB.R); err != nil {
			a.internal(w, r, err)
			return
		}
		name = "servermngt-du-lieu-" + time.Now().Format("20060102-1504") + ".xlsx"
	}
	b, err := xlsx.BuildTemplate(cat, data)
	if err != nil {
		a.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", xlsxType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

// readImport đọc {fileName, data: base64} (JSON để giữ lớp chống CSRF) và parse file Excel.
func (a *API) readImport(w http.ResponseWriter, r *http.Request) (domain.ImportData, bool) {
	var body struct {
		FileName    string `json:"fileName"`
		Data        string `json:"data"`
		AllowUpdate bool   `json:"allowUpdate"` // ô tick "Cho phép cập nhật server đã có"
	}
	r.Body = http.MaxBytesReader(w, r.Body, xlsx.MaxUploadBytes*4/3+4096)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("File quá lớn hoặc dữ liệu gửi lên không hợp lệ (tối đa %d MB)", xlsx.MaxUploadBytes>>20))
		return domain.ImportData{}, false
	}
	if !strings.EqualFold(path.Ext(body.FileName), ".xlsx") {
		writeError(w, http.StatusConflict, "Chỉ nhận file Excel .xlsx (dùng template tải từ hệ thống)")
		return domain.ImportData{}, false
	}
	raw, err := base64.StdEncoding.DecodeString(body.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu file không hợp lệ")
		return domain.ImportData{}, false
	}
	data, err := xlsx.Parse(strings.NewReader(string(raw)))
	if err != nil {
		if xlsx.IsFormatError(err) {
			writeError(w, http.StatusConflict, err.Error())
		} else {
			a.internal(w, r, err)
		}
		return domain.ImportData{}, false
	}
	data.AllowUpdate = body.AllowUpdate
	u, _ := UserFrom(r.Context())
	if sheets := data.AdminSheetsWithRows(); len(sheets) > 0 && !u.Role.AtLeast(auth.RoleAdmin) {
		writeError(w, http.StatusForbidden, fmt.Sprintf("Sheet %s có dữ liệu: cần quyền Quản trị. Xóa các dòng ở các sheet này nếu chỉ nhập server, đấu nối, IP, VLAN, zone",
			strings.Join(sheets, ", ")))
		return domain.ImportData{}, false
	}
	return data, true
}

func (a *API) importPreview(w http.ResponseWriter, r *http.Request) {
	data, ok := a.readImport(w, r)
	if !ok {
		return
	}
	res, err := domain.PreviewImport(r.Context(), a.DB, actorOf(r), data)
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) importApply(w http.ResponseWriter, r *http.Request) {
	data, ok := a.readImport(w, r)
	if !ok {
		return
	}
	res, err := domain.ApplyImport(r.Context(), a.DB, actorOf(r), data)
	var re *domain.RuleError
	if errors.As(err, &re) && len(res.Rows) > 0 {
		// Trả kèm kết quả để giao diện hiện dòng lỗi.
		writeJSON(w, http.StatusConflict, map[string]any{"error": re.Msg, "result": res})
		return
	}
	if err != nil {
		a.domainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------- Backup ----------

func (a *API) backupError(w http.ResponseWriter, r *http.Request, err error) {
	if msg, ok := backup.IsRuleError(err); ok {
		writeError(w, http.StatusConflict, msg)
		return
	}
	a.internal(w, r, err)
}

func (a *API) backupEnabled(w http.ResponseWriter) bool {
	if a.Backup == nil {
		writeError(w, http.StatusNotFound, "Chức năng backup chưa bật")
		return false
	}
	return true
}

func (a *API) backupStatus(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	st, err := a.Backup.GetStatus(r.Context())
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) backupConfig(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	var body backup.ConfigUpdate
	if !decodeJSON(w, r, &body) {
		return
	}
	v, err := backup.SaveConfig(r.Context(), a.DB, actorOf(r), body)
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) backupTest(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	if err := a.Backup.Test(r.Context()); err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kết nối S3 và bucket OK"})
}

func (a *API) backupList(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	list, err := a.Backup.List(r.Context())
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) backupRun(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	info, err := a.Backup.Backup(r.Context(), actorOf(r), backup.KindManual)
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (a *API) backupDownload(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	rc, info, err := a.Backup.Open(r.Context(), r.URL.Query().Get("key"))
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+info.Name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	if info.SHA256 != "" {
		w.Header().Set("X-Checksum-SHA256", info.SHA256)
	}
	// File DB có thể lớn: bỏ WriteTimeout chung cho request này.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	if _, err := io.Copy(w, rc); err != nil {
		a.Log.Warn("tải backup bị ngắt", "key", info.Key, "err", err)
	}
}

type keyBody struct {
	Key string `json:"key"`
}

func (a *API) backupDelete(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	var body keyBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := a.Backup.Delete(r.Context(), actorOf(r), body.Key); err != nil {
		a.backupError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) backupRestore(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	var body struct {
		Key     string `json:"key"`
		Confirm string `json:"confirm"` // phải gõ đúng "RESTORE"
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Confirm != "RESTORE" {
		writeError(w, http.StatusConflict, `Gõ RESTORE để xác nhận`)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	// Không hủy giữa chừng khi trình duyệt đóng: đang thay file DB.
	res, err := a.Backup.Restore(context.WithoutCancel(r.Context()), actorOf(r), body.Key)
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// backupRestoreUpload: restore từ file DB tải lên (body = nội dung file). Header X-Servermngt-Confirm phải là
// "RESTORE"; X-File-Name (tên file, đã encodeURIComponent) và X-Checksum-SHA256 (nếu có thì kiểm) không bắt buộc.
func (a *API) backupRestoreUpload(w http.ResponseWriter, r *http.Request) {
	if !a.backupEnabled(w) {
		return
	}
	if r.Header.Get("X-Servermngt-Confirm") != "RESTORE" {
		writeError(w, http.StatusConflict, `Gõ RESTORE để xác nhận`)
		return
	}
	name, _ := url.QueryUnescape(r.Header.Get("X-File-Name"))
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadSize+1)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(30 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(40 * time.Minute))
	res, err := a.Backup.RestoreUpload(context.WithoutCancel(r.Context()), actorOf(r), r.Body, name, r.Header.Get("X-Checksum-SHA256"))
	if err != nil {
		a.backupError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// exportTable dựng file Excel một sheet từ bảng trình duyệt gửi lên (đúng cột, thứ tự, nội dung đang hiện).
// Chỉ định dạng lại dữ liệu người xem đã thấy, không đọc DB nên không cần ghi lịch sử.
func (a *API) exportTable(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	var t xlsx.Table
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi lên không hợp lệ")
		return
	}
	b, err := xlsx.BuildTable(t)
	if err != nil {
		if xlsx.IsFormatError(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", xlsxType)
	w.Header().Set("Content-Disposition", `attachment; filename="export.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

// nonEmpty bỏ giá trị rỗng của tham số lặp (?type=a&type=b).
func nonEmpty(vals []string) []string {
	var out []string
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
