package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) registerRoutingRoutes(r chi.Router) {
	r.With(middleware.RequirePermission("prd:issue:create", "prd:receipt:create", "prd:issue:read")).Get("/manufacturing/tracking/{variantID}", h.TrackingInfo)
	r.With(middleware.RequirePermission("prd:routing:read")).Get("/manufacturing/routings", h.ListRoutings)
	r.With(middleware.RequirePermission("prd:routing:read")).Get("/manufacturing/routings/{id}", h.GetRouting)
	r.With(middleware.RequirePermission("prd:routing:create")).Post("/manufacturing/routings", h.CreateRouting)
	r.With(middleware.RequirePermission("prd:routing:update")).Put("/manufacturing/routings/{id}", h.UpdateRouting)
	r.With(middleware.RequirePermission("prd:routing:publish")).Post("/manufacturing/routings/{id}/publish", h.PublishRouting)
	r.With(middleware.RequirePermission("prd:routing:create")).Post("/manufacturing/routings/{id}/revisions", h.ReviseRouting)
	r.With(middleware.RequirePermission("prd:workcenter:read")).Get("/manufacturing/resources", h.ListProductionResources)
	r.With(middleware.RequirePermission("prd:workcenter:update")).Post("/manufacturing/work-centers", h.SaveWorkCenter)
	r.With(middleware.RequirePermission("prd:workcenter:update")).Post("/manufacturing/resources", h.SaveProductionResource)
	r.With(middleware.RequirePermission("prd:order:update")).Put("/manufacturing/orders/{id}/routing", h.AssignRouting)
	r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{id}/routing", h.OrderRouting)
	r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{id}/availability", h.OrderAvailability)
	r.With(middleware.RequirePermission("prd:operation:read")).Get("/manufacturing/orders/{orderID}/operations", h.ListOperations)
	r.With(middleware.RequirePermission("prd:operation:record")).Post("/manufacturing/orders/{orderID}/operations/{operationID}/events", h.RecordOperation)
}
func (h *Handler) flowReady(w http.ResponseWriter) bool {
	if h.flow == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس یکپارچه تولید در دسترس نیست", 503))
		return false
	}
	return true
}
func (h *Handler) ListRoutings(w http.ResponseWriter, r *http.Request) {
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
		id, err := uuid.Parse(s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_UUID", "شناسه محصول نامعتبر است", 400))
			return
		}
		product = &id
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	rows, total, err := h.flow.ListRoutings(r.Context(), tenant, product, r.URL.Query().Get("search"), page, per)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"data": rows, "total": total})
}
func (h *Handler) GetRouting(w http.ResponseWriter, r *http.Request) {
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
	out, err := h.flow.GetRouting(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
func (h *Handler) saveRouting(w http.ResponseWriter, r *http.Request, update bool) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var body domain.Routing
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var id *uuid.UUID
	if update {
		value, err := uuidParam(r, "id")
		if err != nil {
			response.Error(w, err)
			return
		}
		id = &value
	}
	out, err := h.flow.SaveRouting(r.Context(), tenant, contextkey.UserID(r.Context()), id, body)
	if err != nil {
		response.Error(w, err)
		return
	}
	if update {
		operationalOK(w, r, out)
	} else {
		operationalCreated(w, r, out)
	}
}
func (h *Handler) CreateRouting(w http.ResponseWriter, r *http.Request) { h.saveRouting(w, r, false) }
func (h *Handler) UpdateRouting(w http.ResponseWriter, r *http.Request) { h.saveRouting(w, r, true) }
func (h *Handler) PublishRouting(w http.ResponseWriter, r *http.Request) {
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
	if err := h.flow.PublishRouting(r.Context(), tenant, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"published": true})
}
func (h *Handler) ReviseRouting(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	old, err := h.flow.GetRouting(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if old.PublishedAt == nil {
		response.Error(w, apperror.New("ROUTING_NOT_PUBLISHED", "از نسخه منتشرشده، نسخه جدید بسازید", 400))
		return
	}
	old.Version = body.Version
	old.RevisionOfID = &id
	out, err := h.flow.SaveRouting(r.Context(), tenant, contextkey.UserID(r.Context()), nil, *old)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, out)
}
func (h *Handler) ListProductionResources(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	c, res, err := h.flow.ProductionResources(r.Context(), tenant)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"work_centers": c, "resources": res})
}
func (h *Handler) SaveWorkCenter(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in domain.WorkCenter
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.flow.SaveWorkCenter(r.Context(), tenant, contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
func (h *Handler) SaveProductionResource(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in domain.ProductionResource
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.flow.SaveResource(r.Context(), tenant, contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
func (h *Handler) AssignRouting(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		RoutingID *uuid.UUID `json:"routing_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.AssignRouting(r.Context(), tenant, contextkey.UserID(r.Context()), id, body.RoutingID); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"saved": true})
}
func (h *Handler) OrderRouting(w http.ResponseWriter, r *http.Request) {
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
	o, err := h.order.Get(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	route := o.RoutingSnapshot
	if route == nil && o.RoutingID != nil {
		if !h.flowReady(w) {
			return
		}
		route, err = h.flow.GetRouting(r.Context(), tenant, *o.RoutingID)
		if err != nil {
			response.Error(w, err)
			return
		}
	}
	operationalOK(w, r, map[string]any{"routing": route, "frozen": o.RoutingSnapshot != nil})
}
func (h *Handler) ListOperations(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.ListOperations(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
func (h *Handler) RecordOperation(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	op, err := uuidParam(r, "operationID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in domain.OperationInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	event, err := h.flow.RecordOperation(r.Context(), tenant, contextkey.UserID(r.Context()), id, op, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": event})
}

func (h *Handler) OrderAvailability(w http.ResponseWriter, r *http.Request) {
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
	out, err := h.flow.OrderAvailability(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) TrackingInfo(w http.ResponseWriter, r *http.Request) {
	if !h.flowReady(w) {
		return
	}
	tenant, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "variantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var warehouse *uuid.UUID
	if s := r.URL.Query().Get("warehouse_id"); s != "" {
		v, err := uuid.Parse(s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_UUID", "شناسه انبار نامعتبر است", 400))
			return
		}
		warehouse = &v
	}
	out, err := h.flow.TrackingInfo(r.Context(), tenant, id, warehouse)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
