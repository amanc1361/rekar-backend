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

func (h *Handler) registerQualityRoutes(r chi.Router) {
	r.With(middleware.RequireAllPermissions("prd:subcontract:manage", "prd:order:correct")).Post("/manufacturing/orders/{orderID}/subcontracts/{subID}/state", h.ChangeSubcontractState)
	r.With(middleware.RequirePermission("prd:subcontract:read")).Get("/manufacturing/orders/{orderID}/subcontracts", h.Subcontracts)
	r.With(middleware.RequirePermission("prd:subcontract:manage")).Post("/manufacturing/orders/{orderID}/subcontracts", h.Subcontracts)
	r.With(middleware.RequirePermission("prd:subcontract:manage")).Post("/manufacturing/orders/{orderID}/subcontracts/{subID}/events", h.SubcontractEvent)
	r.With(middleware.RequirePermission("prd:subcontract:manage")).Post("/manufacturing/orders/{orderID}/subcontracts/{subID}/close", h.CloseSubcontract)
	r.With(middleware.RequireAllPermissions("prd:subcontract:manage", "prd:order:correct")).Post("/manufacturing/orders/{orderID}/subcontracts/{subID}/events/{eventID}/reverse", h.ReverseSubcontractEvent)
	r.With(middleware.RequirePermission("prd:demand:read")).Get("/manufacturing/orders/{orderID}/demands", h.Demands)
	r.With(middleware.RequirePermission("prd:demand:read")).Get("/manufacturing/orders/{orderID}/demand-options", h.DemandOptions)
	r.With(middleware.RequireAllPermissions("prd:demand:manage", "prd:order:update")).Put("/manufacturing/orders/{orderID}/demands", h.Demands)
	r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{orderID}/output-plan", h.OutputPlan)
	r.With(middleware.RequireAllPermissions("prd:output:manage", "prd:cost:read", "prd:order:update")).Put("/manufacturing/orders/{orderID}/output-plan", h.OutputPlan)
	r.With(middleware.RequirePermission("prd:rework:read")).Get("/manufacturing/orders/{orderID}/rework", h.Rework)
	r.With(middleware.RequireAllPermissions("prd:rework:create", "prd:order:update")).Post("/manufacturing/orders/{orderID}/rework", h.Rework)
	r.With(middleware.RequirePermission("prd:rework:read")).Get("/manufacturing/orders/{orderID}/rework/sources", h.ReworkSources)
	r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{orderID}/outputs", h.OutputSummary)
	r.With(middleware.RequirePermission("prd:trace:read")).Get("/manufacturing/reports/genealogy", h.Genealogy)
	r.With(middleware.RequirePermission("prd:quality:read")).Get("/manufacturing/orders/{orderID}/quality/targets", h.QualityTargets)
	r.With(middleware.RequirePermission("prd:quality:read")).Get("/manufacturing/quality/templates", h.ListQualityTemplates)
	r.With(middleware.RequirePermission("prd:quality:manage")).Post("/manufacturing/quality/templates", h.CreateQualityTemplate)
	r.With(middleware.RequirePermission("prd:quality:read")).Get("/manufacturing/orders/{orderID}/quality", h.ListQuality)
	r.With(middleware.RequirePermission("prd:quality:record")).Post("/manufacturing/orders/{orderID}/quality", h.RecordQuality)
	r.With(middleware.RequirePermission("prd:quality:approve")).Post("/manufacturing/orders/{orderID}/quality/{id}/approve", h.ApproveQuality)
}
func (h *Handler) ListQualityTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	rows, total, err := h.flow.ListQualityTemplates(r.Context(), tenant, page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}
func (h *Handler) CreateQualityTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in domain.QualityTemplate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.flow.CreateQualityTemplate(r.Context(), tenant, contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, out)
}
func (h *Handler) ListQuality(w http.ResponseWriter, r *http.Request) {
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
	rows, total, err := h.flow.ListQuality(r.Context(), tenant, order, page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}
func (h *Handler) RecordQuality(w http.ResponseWriter, r *http.Request) {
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
	var in domain.QualityInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	id, err := h.flow.RecordQuality(r.Context(), tenant, contextkey.UserID(r.Context()), order, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": id})
}
func (h *Handler) ApproveQuality(w http.ResponseWriter, r *http.Request) {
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
	if err := h.flow.ApproveQuality(r.Context(), tenant, contextkey.UserID(r.Context()), order, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"approved": true})
}

func (h *Handler) QualityTargets(w http.ResponseWriter, r *http.Request) {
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
	out, err := h.flow.QualityTargets(r.Context(), tenant, order)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) Genealogy(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var variant, batch *uuid.UUID
	for key, target := range map[string]**uuid.UUID{"variant_id": &variant, "batch_id": &batch} {
		if s := r.URL.Query().Get(key); s != "" {
			v, err := uuid.Parse(s)
			if err != nil {
				response.Error(w, apperror.New("INVALID_UUID", "شناسه فیلتر ردیابی نامعتبر است", 400))
				return
			}
			*target = &v
		}
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	rows, total, err := h.flow.Genealogy(r.Context(), tenant, variant, batch, r.URL.Query().Get("serial"), r.URL.Query().Get("batch_number"), page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}

func (h *Handler) OutputSummary(w http.ResponseWriter, r *http.Request) {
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
	out, err := h.flow.OutputSummary(r.Context(), tenant, order)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) Rework(w http.ResponseWriter, r *http.Request) {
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
		out, err := h.flow.Rework(r.Context(), tenant, order)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, out)
		return
	}
	var in usecase.ReworkInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	id, err := h.flow.LinkRework(r.Context(), tenant, contextkey.UserID(r.Context()), order, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": id})
}
func (h *Handler) ReworkSources(w http.ResponseWriter, r *http.Request) {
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
	rows, total, err := h.flow.ReworkSources(r.Context(), tenant, order, page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}

func (h *Handler) OutputPlan(w http.ResponseWriter, r *http.Request) {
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
		out, err := h.flow.OutputPlan(r.Context(), tenant, order)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, out)
		return
	}
	var in usecase.OutputPlan
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.SaveOutputPlan(r.Context(), tenant, contextkey.UserID(r.Context()), order, in); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"saved": true})
}

func (h *Handler) Demands(w http.ResponseWriter, r *http.Request) {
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
		out, err := h.flow.Demands(r.Context(), tenant, order)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, out)
		return
	}
	var in struct {
		Rows []usecase.DemandAllocation `json:"rows"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.SaveDemands(r.Context(), tenant, contextkey.UserID(r.Context()), order, in.Rows); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"saved": true})
}
func (h *Handler) DemandOptions(w http.ResponseWriter, r *http.Request) {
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
	rows, total, err := h.flow.DemandOptions(r.Context(), tenant, order, r.URL.Query().Get("source_type"), page)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}

func (h *Handler) Subcontracts(w http.ResponseWriter, r *http.Request) {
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
		out, err := h.flow.Subcontracts(r.Context(), tenant, order)
		if err != nil {
			response.Error(w, err)
			return
		}
		operationalOK(w, r, out)
		return
	}
	var in usecase.SubcontractInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	id, err := h.flow.CreateSubcontract(r.Context(), tenant, contextkey.UserID(r.Context()), order, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": id})
}
func (h *Handler) SubcontractEvent(w http.ResponseWriter, r *http.Request) {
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
	sub, err := uuidParam(r, "subID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in usecase.SubcontractEventInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if in.Kind == "service" && (!middleware.Allowed(r.Context(), "prd:cost:read") || !middleware.Allowed(r.Context(), "prd:cost:create")) {
		response.Error(w, apperror.New("COST_PERMISSION_REQUIRED", "ثبت ارتباط هزینه خدمت به مجوز هزینه نیاز دارد", 403))
		return
	}
	id, err := h.flow.SubcontractEvent(r.Context(), tenant, contextkey.UserID(r.Context()), order, sub, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": id})
}
func (h *Handler) CloseSubcontract(w http.ResponseWriter, r *http.Request) {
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
	sub, err := uuidParam(r, "subID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.CloseSubcontract(r.Context(), tenant, contextkey.UserID(r.Context()), order, sub); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"closed": true})
}
func (h *Handler) ReverseSubcontractEvent(w http.ResponseWriter, r *http.Request) {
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
	sub, err := uuidParam(r, "subID")
	if err != nil {
		response.Error(w, err)
		return
	}
	event, err := uuidParam(r, "eventID")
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
	if err := h.flow.ReverseSubcontractEvent(r.Context(), tenant, contextkey.UserID(r.Context()), order, sub, event, in.Reason); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"reversed": true})
}

func (h *Handler) ChangeSubcontractState(w http.ResponseWriter, r *http.Request) {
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
	sub, err := uuidParam(r, "subID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.ChangeSubcontractState(r.Context(), tenant, contextkey.UserID(r.Context()), order, sub, in.Target, in.Reason); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"saved": true})
}
