package docshare

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — مدیریت لینک (عضو با مجوز خواندن همان نوع سند) و صفحه‌ی عمومی (بدون ورود)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"))
		r.Get("/document-shares", h.active)
		r.Post("/document-shares", h.create)
		r.Delete("/document-shares/{id}", h.revoke)
	})
	r.Get("/public/document-shares/{token}", h.public)
}

// canRead — مجوز خواندن نوع سند (مالک همه را دارد)
func canRead(r *http.Request, docType string) error {
	perm := ReadPerm[docType]
	if perm == "" {
		return apperror.New("INVALID_DOC_TYPE", "نوع سند نامعتبر است", 400)
	}
	if contextkey.IsOwner(r.Context()) || contextkey.HasPermission(r.Context(), perm) {
		return nil
	}
	return apperror.ErrForbidden
}

type docRef struct {
	DocType string    `json:"doc_type"`
	DocID   uuid.UUID `json:"doc_id"`
}

func (h *Handler) active(w http.ResponseWriter, r *http.Request) {
	ref := docRef{DocType: r.URL.Query().Get("doc_type")}
	id, err := uuid.Parse(r.URL.Query().Get("doc_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	ref.DocID = id
	if err := canRead(r, ref.DocType); err != nil {
		response.Error(w, err)
		return
	}
	sh, err := h.svc.Active(r.Context(), contextkey.TenantID(r.Context()), ref.DocType, ref.DocID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, sh)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var ref docRef
	if err := json.NewDecoder(r.Body).Decode(&ref); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if err := canRead(r, ref.DocType); err != nil {
		response.Error(w, err)
		return
	}
	sh, err := h.svc.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), ref.DocType, ref.DocID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, sh)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.svc.Revoke(r.Context(), contextkey.TenantID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Resolve(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	response.OK(w, out)
}
