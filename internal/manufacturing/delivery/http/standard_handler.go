package http

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"net/http"
	"strconv"
)

func (h *Handler) registerStandardRoutes(r chi.Router) {
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/overhead-rules", h.OverheadRules)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:overhead:manage")).Post("/manufacturing/overhead-rules", h.OverheadRules)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:overhead:manage")).Post("/manufacturing/overhead-rules/{id}/publish", h.PublishOverhead)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderID}/overhead-applications", h.OverheadApplications)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:cost:create", "prd:overhead:apply")).Post("/manufacturing/orders/{orderID}/overhead-applications", h.OverheadApplications)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:cost:delete", "prd:overhead:apply")).Post("/manufacturing/orders/{orderID}/overhead-applications/{id}/reverse", h.ReverseOverhead)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderID}/wip", h.WIPAt)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/standard-costs", h.ListStandards)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:standard:manage")).Post("/manufacturing/standard-costs", h.CreateStandard)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:standard:publish")).Post("/manufacturing/standard-costs/{id}/publish", h.PublishStandard)
	r.With(middleware.RequireAllPermissions("prd:cost:read", "prd:order:update")).Put("/manufacturing/orders/{orderID}/standard-cost", h.AssignStandard)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderID}/standard-cost", h.CompareStandard)
}
func (h *Handler) ListStandards(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var product *uuid.UUID
	if s := r.URL.Query().Get("product_id"); s != "" {
		v, err := uuid.Parse(s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_UUID", "شناسه محصول نامعتبر است", 400))
			return
		}
		product = &v
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	rows, total, err := h.flow.ListStandards(r.Context(), tenant, product, page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}
func (h *Handler) CreateStandard(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in domain.StandardCost
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.flow.CreateStandard(r.Context(), tenant, contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, out)
}
func (h *Handler) PublishStandard(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.PublishStandard(r.Context(), tenant, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"published": true})
}
func (h *Handler) AssignStandard(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		ID *uuid.UUID `json:"standard_cost_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.AssignStandard(r.Context(), tenant, contextkey.UserID(r.Context()), order, in.ID); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"saved": true})
}
func (h *Handler) CompareStandard(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.CompareStandard(r.Context(), tenant, order)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) WIPAt(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	out, err := h.flow.WIPAt(r.Context(), tenant, order, r.URL.Query().Get("as_of"), page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) OverheadRules(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.Method == http.MethodGet {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		rows, total, err := h.flow.ListOverheadRules(r.Context(), tenant, page)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, map[string]any{"data": rows, "total": total})
		return
	}
	var in usecase.OverheadRule
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.flow.CreateOverheadRule(r.Context(), tenant, contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, out)
}
func (h *Handler) PublishOverhead(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.PublishOverhead(r.Context(), tenant, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"published": true})
}
func (h *Handler) OverheadApplications(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.Method == http.MethodGet {
		rows, err := h.flow.OverheadApplications(r.Context(), tenant, order)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, rows)
		return
	}
	var in usecase.ApplyOverheadInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	id, err := h.flow.ApplyOverhead(r.Context(), tenant, contextkey.UserID(r.Context()), order, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": id})
}
func (h *Handler) ReverseOverhead(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	order, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.ReverseOverhead(r.Context(), tenant, contextkey.UserID(r.Context()), order, id, in.Reason); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"reversed": true})
}
