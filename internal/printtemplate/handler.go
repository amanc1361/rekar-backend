package printtemplate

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

// RegisterRoutes — خواندن برای همه‌ی اعضای شرکت (هر کس چاپ می‌کند قالب لازم دارد)؛ تغییر با مجوز مدیریت قالب‌ها
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"))
		manage := middleware.RequirePermission("store:print_template:manage")
		r.Get("/print-templates", h.list)
		r.Get("/print-templates/variant-attributes", h.variantAttributes)
		r.Get("/print-templates/{id}", h.get)
		r.With(manage).Post("/print-templates", h.create)
		r.With(manage).Put("/print-templates/{id}", h.update)
		r.With(manage).Post("/print-templates/{id}/default", h.setDefault)
		r.With(manage).Delete("/print-templates/{id}", h.delete)
	})
}

func tn(r *http.Request) uuid.UUID { return contextkey.TenantID(r.Context()) }

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func decodeInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	var in Input
	r.Body = http.MaxBytesReader(w, r.Body, maxConfigBytes+64<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return in, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر یا بیش از حد بزرگ است", 400)
	}
	return in, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context(), tn(r), r.URL.Query().Get("doc_type"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Get(r.Context(), tn(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decodeInput(w, r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Create(r.Context(), tn(r), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := decodeInput(w, r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Update(r.Context(), tn(r), id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) setDefault(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.svc.SetDefault(r.Context(), tn(r), id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.svc.Delete(r.Context(), tn(r), id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) variantAttributes(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.VariantAttributes(r.Context(), tn(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}
