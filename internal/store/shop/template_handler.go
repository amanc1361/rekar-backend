package shop

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListTemplates(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		response.Error(w, apperror.New("SHOP_TEMPLATE_SIZE", "حجم فایل قالب حداکثر ۶۴ کیلوبایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.ImportTemplate(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), raw)
	reply(w, out, err)
}

func (h *Handler) activateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ActivateTemplate(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) templateVersions(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ListTemplateVersions(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) restoreTemplateVersion(w http.ResponseWriter, r *http.Request) {
	templateID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.RestoreTemplateVersion(r.Context(), contextkey.TenantID(r.Context()), templateID, versionID)
	reply(w, out, err)
}

func (h *Handler) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeleteTemplate(r.Context(), contextkey.TenantID(r.Context()), id))
}
