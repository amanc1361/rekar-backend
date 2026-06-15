package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

// shippingResponse — خروجی API برای یک روش ارسال
type shippingResponse struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	CostType      string    `json:"cost_type"`
	BaseCost      string    `json:"base_cost"`
	FreeAbove     *string   `json:"free_above"`
	EstimatedDays string    `json:"estimated_days"`
	IsActive      bool      `json:"is_active"`
	SortOrder     int       `json:"sort_order"`
}

func toShippingResponse(m *domain.ShippingMethod) shippingResponse {
	r := shippingResponse{
		ID:            m.ID,
		Name:          m.Name,
		Description:   m.Description,
		CostType:      m.CostType,
		BaseCost:      m.BaseCost.StringFixed(0),
		EstimatedDays: m.EstimatedDays,
		IsActive:      m.IsActive,
		SortOrder:     m.SortOrder,
	}
	if m.FreeAbove != nil {
		s := m.FreeAbove.StringFixed(0)
		r.FreeAbove = &s
	}
	return r
}

type shippingRequest struct {
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	CostType      string  `json:"cost_type"`
	BaseCost      string  `json:"base_cost"`
	FreeAbove     *string `json:"free_above"`
	EstimatedDays string  `json:"estimated_days"`
	IsActive      *bool   `json:"is_active"`
	SortOrder     int     `json:"sort_order"`
}

// ─── عمومی: لیست روش‌های ارسال فعال برای انتخاب در checkout ──────

func (h *OnlineHandler) publicListShipping(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.shipping == nil {
		response.OK(w, []shippingResponse{})
		return
	}
	list, err := h.shipping.List(r.Context(), tenantID, true)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]shippingResponse, 0, len(list))
	for _, m := range list {
		out = append(out, toShippingResponse(m))
	}
	response.OK(w, out)
}

// ─── admin: مدیریت روش‌های ارسال ────────────────────────────────

func (h *OnlineHandler) adminListShipping(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.shipping.List(r.Context(), tenantID, false)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]shippingResponse, 0, len(list))
	for _, m := range list {
		out = append(out, toShippingResponse(m))
	}
	response.OK(w, out)
}

func parseShippingRequest(req shippingRequest, tenantID uuid.UUID, m *domain.ShippingMethod) error {
	if req.Name == "" {
		return apperror.New("INVALID_INPUT", "نام روش ارسال الزامی است", 400)
	}
	costType := req.CostType
	if costType == "" {
		costType = domain.ShippingFlat
	}
	if costType != domain.ShippingFlat && costType != domain.ShippingFree && costType != domain.ShippingThreshold {
		return apperror.New("INVALID_COST_TYPE", "نوع هزینه نامعتبر است", 400)
	}
	base := decimal.Zero
	if req.BaseCost != "" {
		b, err := decimal.NewFromString(req.BaseCost)
		if err != nil {
			return apperror.New("INVALID_COST", "هزینه‌ی پایه نامعتبر است", 400)
		}
		base = b
	}
	m.TenantID = tenantID
	m.Name = req.Name
	m.Description = req.Description
	m.CostType = costType
	m.BaseCost = base
	m.EstimatedDays = req.EstimatedDays
	m.SortOrder = req.SortOrder
	m.IsActive = true
	if req.IsActive != nil {
		m.IsActive = *req.IsActive
	}
	m.FreeAbove = nil
	if req.FreeAbove != nil && *req.FreeAbove != "" {
		fa, err := decimal.NewFromString(*req.FreeAbove)
		if err != nil {
			return apperror.New("INVALID_FREE_ABOVE", "آستانه‌ی ارسال رایگان نامعتبر است", 400)
		}
		m.FreeAbove = &fa
	}
	return nil
}

func (h *OnlineHandler) adminCreateShipping(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req shippingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	m := &domain.ShippingMethod{}
	if err := parseShippingRequest(req, tenantID, m); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.shipping.Create(r.Context(), m); err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toShippingResponse(m))
}

func (h *OnlineHandler) adminUpdateShipping(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req shippingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	m := &domain.ShippingMethod{ID: id}
	if err := parseShippingRequest(req, tenantID, m); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.shipping.Update(r.Context(), m); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toShippingResponse(m))
}

func (h *OnlineHandler) adminDeleteShipping(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.shipping.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}
