package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/subscription/domain"
)

// ── Plan ─────────────────────────────────────────────

type PlanResponse struct {
	ID           string         `json:"id"`
	Code         string         `json:"code"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	DurationDays int            `json:"duration_days"`
	PriceIRR     int64          `json:"price_irr"`
	IsActive     bool           `json:"is_active"`
	Limits       map[string]any `json:"limits"`
	DisplayOrder int            `json:"display_order"`
}

func PlanToResponse(p *domain.Plan) *PlanResponse {
	r := &PlanResponse{
		ID:           p.ID.String(),
		Code:         p.Code,
		Name:         p.Name,
		Description:  p.Description,
		DurationDays: p.DurationDays,
		PriceIRR:     p.PriceIRR,
		IsActive:     p.IsActive,
		DisplayOrder: p.DisplayOrder,
		Limits:       map[string]any{},
	}
	if len(p.Limits) > 0 {
		_ = json.Unmarshal(p.Limits, &r.Limits)
	}
	return r
}

type CreatePlanRequest struct {
	Code         string         `json:"code"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	DurationDays int            `json:"duration_days"`
	PriceIRR     int64          `json:"price_irr"`
	IsActive     bool           `json:"is_active"`
	Limits       map[string]any `json:"limits"`
	DisplayOrder int            `json:"display_order"`
}

type UpdatePlanRequest = CreatePlanRequest

// ── Subscription ─────────────────────────────────────

type SubscriptionResponse struct {
	ID                 string  `json:"id"`
	TenantID           string  `json:"tenant_id"`
	PlanID             *string `json:"plan_id,omitempty"`
	Status             string  `json:"status"`
	TrialStartsAt      string  `json:"trial_starts_at"`
	TrialEndsAt        string  `json:"trial_ends_at"`
	CurrentPeriodStart *string `json:"current_period_start,omitempty"`
	CurrentPeriodEnd   *string `json:"current_period_end,omitempty"`
	HasUsedTrial       bool    `json:"has_used_trial"`
	CancelledAt        *string `json:"cancelled_at,omitempty"`
	CancelReason       string  `json:"cancel_reason,omitempty"`
	IsActive           bool    `json:"is_active"`
	DaysRemaining      int     `json:"days_remaining"`
	EffectiveEndsAt    string  `json:"effective_ends_at"`
	// اگر plan مرتبط بود
	Plan *PlanResponse `json:"plan,omitempty"`
}

func SubscriptionToResponse(s *domain.Subscription, plan *domain.Plan) *SubscriptionResponse {
	r := &SubscriptionResponse{
		ID:              s.ID.String(),
		TenantID:        s.TenantID.String(),
		Status:          string(s.Status),
		TrialStartsAt:   s.TrialStartsAt.Format(time.RFC3339),
		TrialEndsAt:     s.TrialEndsAt.Format(time.RFC3339),
		HasUsedTrial:    s.HasUsedTrial,
		IsActive:        s.IsActive(),
		DaysRemaining:   s.DaysRemaining(),
		EffectiveEndsAt: s.EffectiveEndsAt().Format(time.RFC3339),
		CancelReason:    s.CancelReason,
	}
	if s.PlanID != nil {
		id := s.PlanID.String()
		r.PlanID = &id
	}
	if s.CurrentPeriodStart != nil {
		v := s.CurrentPeriodStart.Format(time.RFC3339)
		r.CurrentPeriodStart = &v
	}
	if s.CurrentPeriodEnd != nil {
		v := s.CurrentPeriodEnd.Format(time.RFC3339)
		r.CurrentPeriodEnd = &v
	}
	if s.CancelledAt != nil {
		v := s.CancelledAt.Format(time.RFC3339)
		r.CancelledAt = &v
	}
	if plan != nil {
		r.Plan = PlanToResponse(plan)
	}
	return r
}

type CancelRequest struct {
	Reason string `json:"reason"`
}

// ── Payment ──────────────────────────────────────────

type InitiatePaymentRequest struct {
	PlanID uuid.UUID `json:"plan_id"`
	Mobile string    `json:"mobile,omitempty"`
	Email  string    `json:"email,omitempty"`
}

type InitiatePaymentResponse struct {
	PaymentID   string `json:"payment_id"`
	RedirectURL string `json:"redirect_url"`
	Authority   string `json:"authority"`
}

type PaymentResponse struct {
	ID                      string  `json:"id"`
	TenantID                string  `json:"tenant_id"`
	PlanID                  string  `json:"plan_id"`
	AmountIRR               int64   `json:"amount_irr"`
	Status                  string  `json:"status"`
	Gateway                 string  `json:"gateway"`
	GatewayAuthority        string  `json:"gateway_authority,omitempty"`
	GatewayRefID            string  `json:"gateway_ref_id,omitempty"`
	GatewayCardPAN          string  `json:"gateway_card_pan,omitempty"`
	ActivatedSubscriptionID *string `json:"activated_subscription_id,omitempty"`
	InitiatedAt             string  `json:"initiated_at"`
	PaidAt                  *string `json:"paid_at,omitempty"`
	VerifiedAt              *string `json:"verified_at,omitempty"`
	FailedAt                *string `json:"failed_at,omitempty"`
	FailureReason           string  `json:"failure_reason,omitempty"`
}

func PaymentToResponse(p *domain.Payment) *PaymentResponse {
	r := &PaymentResponse{
		ID:               p.ID.String(),
		TenantID:         p.TenantID.String(),
		PlanID:           p.PlanID.String(),
		AmountIRR:        p.AmountIRR,
		Status:           string(p.Status),
		Gateway:          p.Gateway,
		GatewayAuthority: p.GatewayAuthority,
		GatewayRefID:     p.GatewayRefID,
		GatewayCardPAN:   p.GatewayCardPAN,
		InitiatedAt:      p.InitiatedAt.Format(time.RFC3339),
		FailureReason:    p.FailureReason,
	}
	if p.ActivatedSubscriptionID != nil {
		id := p.ActivatedSubscriptionID.String()
		r.ActivatedSubscriptionID = &id
	}
	if p.PaidAt != nil {
		v := p.PaidAt.Format(time.RFC3339)
		r.PaidAt = &v
	}
	if p.VerifiedAt != nil {
		v := p.VerifiedAt.Format(time.RFC3339)
		r.VerifiedAt = &v
	}
	if p.FailedAt != nil {
		v := p.FailedAt.Format(time.RFC3339)
		r.FailedAt = &v
	}
	return r
}

type VerifyResponse struct {
	Payment      *PaymentResponse      `json:"payment"`
	Subscription *SubscriptionResponse `json:"subscription,omitempty"`
}

// ── Zarinpal Config ──────────────────────────────────

type ZarinpalConfigResponse struct {
	Provider         string `json:"provider"`
	MerchantID       string `json:"merchant_id"`
	HasParsianPIN    bool   `json:"has_parsian_pin"`
	HasZibalMerchant bool   `json:"has_zibal_merchant"`
	IsSandbox        bool   `json:"is_sandbox"`
	CallbackURL      string `json:"callback_url"`
	UpdatedAt        string `json:"updated_at"`
}

func ZarinpalConfigToResponse(c *domain.ZarinpalConfig) *ZarinpalConfigResponse {
	return &ZarinpalConfigResponse{
		Provider:         c.Provider,
		MerchantID:       c.MerchantID,
		HasParsianPIN:    c.HasParsianPIN,
		HasZibalMerchant: c.HasZibalMerchant,
		IsSandbox:        c.IsSandbox,
		CallbackURL:      c.CallbackURL,
		UpdatedAt:        c.UpdatedAt.Format(time.RFC3339),
	}
}

type SaveZarinpalConfigRequest struct {
	Provider      string `json:"provider"`
	MerchantID    string `json:"merchant_id"`
	ParsianPIN    string `json:"parsian_pin"`
	ZibalMerchant string `json:"zibal_merchant"`
	IsSandbox     bool   `json:"is_sandbox"`
	CallbackURL   string `json:"callback_url"`
}
