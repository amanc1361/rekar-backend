package customfields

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

// تعریف‌ها: خواندن برای همه‌ی اعضا، تغییر با مجوز قالب‌های چاپ و فیلدهای اختصاصی؛ مقدارها: هر عضو (همراه سند)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"))
		manage := middleware.RequirePermission("store:print_template:manage")
		r.Get("/custom-fields", h.listDefs)
		r.With(manage).Post("/custom-fields", h.saveDef)
		r.With(manage).Put("/custom-fields/{id}", h.saveDef)
		r.With(manage).Delete("/custom-fields/{id}", h.deleteDef)
		r.Get("/custom-values/{docType}/{docID}", h.values)
		r.Put("/custom-values/{docType}/{docID}", h.saveValues)
	})
}

func tn(r *http.Request) uuid.UUID { return contextkey.TenantID(r.Context()) }

func (h *Handler) listDefs(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListDefs(r.Context(), tn(r), r.URL.Query().Get("doc_type"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) saveDef(w http.ResponseWriter, r *http.Request) {
	var in DefInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	var idp *uuid.UUID
	if v := chi.URLParam(r, "id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		idp = &id
	}
	id, err := h.svc.SaveDef(r.Context(), tn(r), idp, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"id": id})
}

func (h *Handler) deleteDef(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.svc.DeleteDef(r.Context(), tn(r), id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func docParams(r *http.Request) (string, uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "docID"))
	if err != nil {
		return "", uuid.Nil, apperror.ErrInvalidID
	}
	return chi.URLParam(r, "docType"), id, nil
}

func (h *Handler) values(w http.ResponseWriter, r *http.Request) {
	dt, id, err := docParams(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Values(r.Context(), tn(r), dt, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) saveValues(w http.ResponseWriter, r *http.Request) {
	dt, id, err := docParams(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var vals map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&vals); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if err := h.svc.SaveValues(r.Context(), tn(r), dt, id, vals); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
