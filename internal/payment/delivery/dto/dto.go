// Package dto — request/response shapes برای payment endpoints
package dto

import (
	"time"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/pkg/utils"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Public endpoints
// ════════════════════════════════════════════════════════════════════

// InitiatePaymentResponse — پاسخ initiate
type InitiatePaymentResponse struct {
	TransactionID string `json:"transaction_id"`
	RedirectURL   string `json:"redirect_url"`
	Authority     string `json:"authority"`
}

// VerifyPaymentResponse — پاسخ verify (برای frontend)
type VerifyPaymentResponse struct {
	Success       bool   `json:"success"`
	OrderID       string `json:"order_id"`
	OrderNumber   string `json:"order_number"`
	TransactionID string `json:"transaction_id"`
	RefID         string `json:"ref_id,omitempty"`
	FailureCode   string `json:"failure_code,omitempty"`
	FailureReason string `json:"failure_reason,omitempty"`
}

// ════════════════════════════════════════════════════════════════════
// Admin endpoints
// ════════════════════════════════════════════════════════════════════

// GatewayResponse — برای نمایش به admin (credentials masked)
type GatewayResponse struct {
	ID               string                 `json:"id"`
	Provider         string                 `json:"provider"`
	IsEnabled        bool                   `json:"is_enabled"`
	IsSandbox        bool                   `json:"is_sandbox"`
	IsDefault        bool                   `json:"is_default"`
	MerchantIDMasked string                 `json:"merchant_id_masked"`
	HasAPIKey        bool                   `json:"has_api_key"`
	CallbackURL      string                 `json:"callback_url,omitempty"`
	AdditionalConfig map[string]interface{} `json:"additional_config,omitempty"`
	CreatedAt        time.Time              `json:"created_at"`
	UpdatedAt        time.Time              `json:"updated_at"`
}

func GatewayToResponse(g *domain.PaymentGateway) *GatewayResponse {
	return &GatewayResponse{
		ID:               g.ID.String(),
		Provider:         g.Provider,
		IsEnabled:        g.IsEnabled,
		IsSandbox:        g.IsSandbox,
		IsDefault:        g.IsDefault,
		MerchantIDMasked: utils.MaskCredential(g.MerchantID),
		HasAPIKey:        g.APIKey != "",
		CallbackURL:      g.CallbackURL,
		AdditionalConfig: g.AdditionalConfig,
		CreatedAt:        g.CreatedAt,
		UpdatedAt:        g.UpdatedAt,
	}
}

func GatewaysToResponse(gws []*domain.PaymentGateway) []*GatewayResponse {
	out := make([]*GatewayResponse, 0, len(gws))
	for _, g := range gws {
		out = append(out, GatewayToResponse(g))
	}
	return out
}

// UpsertGatewayRequest — برای create/update
type UpsertGatewayRequest struct {
	Provider         string                 `json:"provider"`
	IsEnabled        bool                   `json:"is_enabled"`
	IsSandbox        bool                   `json:"is_sandbox"`
	IsDefault        bool                   `json:"is_default"`
	MerchantID       string                 `json:"merchant_id"`
	APIKey           string                 `json:"api_key,omitempty"`
	CallbackURL      string                 `json:"callback_url,omitempty"`
	AdditionalConfig map[string]interface{} `json:"additional_config,omitempty"`
}

// ════════════════════════════════════════════════════════════════════
// Transaction listing (برای admin order detail page)
// ════════════════════════════════════════════════════════════════════

type TransactionResponse struct {
	ID              string          `json:"id"`
	OrderID         string          `json:"order_id"`
	Provider        string          `json:"provider"`
	Status          string          `json:"status"`
	Amount          decimal.Decimal `json:"amount"`
	CurrencyCode    string          `json:"currency_code"`
	ProviderRefID   string          `json:"provider_ref_id,omitempty"`
	InitiatedAt     time.Time       `json:"initiated_at"`
	CompletedAt     *time.Time      `json:"completed_at,omitempty"`
	FailureCode     string          `json:"failure_code,omitempty"`
	FailureReason   string          `json:"failure_reason,omitempty"`
}

func TransactionToResponse(t *domain.PaymentTransaction) *TransactionResponse {
	return &TransactionResponse{
		ID:            t.ID.String(),
		OrderID:       t.OrderID.String(),
		Provider:      t.Provider,
		Status:        string(t.Status),
		Amount:        t.Amount,
		CurrencyCode:  t.CurrencyCode,
		ProviderRefID: t.ProviderRefID,
		InitiatedAt:   t.InitiatedAt,
		CompletedAt:   t.CompletedAt,
		FailureCode:   t.FailureCode,
		FailureReason: t.FailureReason,
	}
}
