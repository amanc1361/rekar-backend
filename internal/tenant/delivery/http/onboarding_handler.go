package http

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/onboarding"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// SetOnboardingUseCase — تزریق usecase راه‌اندازی (setter تا امضای NewHandler دست‌نخورده بماند)
func (h *Handler) SetOnboardingUseCase(uc *onboarding.UseCase) { h.onboarding = uc }

type onboardingRequest struct {
	BusinessType string `json:"business_type" validate:"required,oneof=retail service company manufacturing"`
	UIMode       string `json:"ui_mode"       validate:"omitempty,oneof=simple full"`
}

type onboardingResponse struct {
	ChartSeeded      bool   `json:"chart_seeded"`
	WarehouseCreated bool   `json:"warehouse_created"`
	LinkedAccounts   int    `json:"linked_accounts"`
	UIMode           string `json:"ui_mode"`
}

// POST /tenants/{tenantID}/onboarding
// راه‌اندازی خودکار: seed کدینگ + انبار پیش‌فرض + اتصال همه‌ی حساب‌های تنظیمات.
// idempotent — چند بار صدا زدن ایمن است.
func (h *Handler) RunOnboarding(w http.ResponseWriter, r *http.Request) {
	if h.onboarding == nil {
		response.Error(w, errNotConfigured)
		return
	}
	var req onboardingRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	res, err := h.onboarding.Execute(r.Context(), onboarding.Input{
		TenantID: tenantID, BusinessType: req.BusinessType, UIMode: req.UIMode,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, onboardingResponse{
		ChartSeeded: res.ChartSeeded, WarehouseCreated: res.WarehouseCreated,
		LinkedAccounts: res.LinkedAccounts, UIMode: res.UIMode,
	})
}

type uiModeRequest struct {
	UIMode string `json:"ui_mode" validate:"required,oneof=simple full"`
}

// PUT /tenants/{tenantID}/ui-mode — سوییچ نمای ساده/کامل
func (h *Handler) SetUIMode(w http.ResponseWriter, r *http.Request) {
	if h.onboarding == nil {
		response.Error(w, errNotConfigured)
		return
	}
	var req uiModeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.onboarding.SetUIMode(r.Context(), tenantID, req.UIMode); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"ui_mode": req.UIMode})
}
