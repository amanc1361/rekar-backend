package shop

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) modules(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListModules(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}
func (h *Handler) importModule(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		response.Error(w, apperror.New("SHOP_MODULE_SIZE", "حجم فایل ماژول حداکثر ۶۴ کیلوبایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.ImportModule(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), raw)
	reply(w, out, err)
}
func (h *Handler) setModuleState(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Enabled   bool `json:"enabled"`
		SortOrder int  `json:"sort_order"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.SetModuleState(r.Context(), contextkey.TenantID(r.Context()), id, in.Enabled, in.SortOrder)
	reply(w, out, err)
}
func (h *Handler) publishModule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.PublishModule(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id)
	reply(w, out, err)
}
func (h *Handler) moduleVersions(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ListModuleVersions(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}
func (h *Handler) restoreModuleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.RestoreModuleVersion(r.Context(), contextkey.TenantID(r.Context()), id, versionID)
	reply(w, out, err)
}
func (h *Handler) deleteModule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeleteModule(r.Context(), contextkey.TenantID(r.Context()), id))
}
