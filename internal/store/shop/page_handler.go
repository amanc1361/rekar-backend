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

func (h *Handler) pages(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPages(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) savePage(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
	if err != nil {
		response.Error(w, apperror.New("SHOP_PAGE_SIZE", "حجم صفحه حداکثر ۱۲۸ کیلوبایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.SavePage(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), raw)
	reply(w, out, err)
}

func pageID(r *http.Request) (uuid.UUID, error) { return uuid.Parse(chi.URLParam(r, "id")) }

func (h *Handler) publishPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.PublishPage(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) unpublishPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.UnpublishPage(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) deletePage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeletePage(r.Context(), contextkey.TenantID(r.Context()), id))
}

func (h *Handler) pageVersions(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ListPageVersions(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) restorePageVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.RestorePageVersion(r.Context(), contextkey.TenantID(r.Context()), id, versionID)
	reply(w, out, err)
}

func (h *Handler) publicPage(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PublicPage(r.Context(), chi.URLParam(r, "subdomain"), chi.URLParam(r, "slug"))
	reply(w, out, err)
}
