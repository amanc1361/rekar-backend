package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ── Currency ─────────────────────────────────────────────────────

type CurrencyResponse struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Symbol        string `json:"symbol"`
	DecimalPlaces int    `json:"decimal_places"`
	IsActive      bool   `json:"is_active"`
}

func ToCurrencyResponse(c *domain.Currency) *CurrencyResponse {
	return &CurrencyResponse{
		Code: c.Code, Name: c.Name, Symbol: c.Symbol,
		DecimalPlaces: c.DecimalPlaces, IsActive: c.IsActive,
	}
}

// ── Exchange Rate ────────────────────────────────────────────────

type ExchangeRateResponse struct {
	ID           uuid.UUID `json:"id"`
	FromCurrency string    `json:"from_currency"`
	ToCurrency   string    `json:"to_currency"`
	Rate         string    `json:"rate"`
	RateDate     string    `json:"rate_date"`
	CreatedAt    time.Time `json:"created_at"`
}

func ToExchangeRateResponse(r *domain.ExchangeRate) *ExchangeRateResponse {
	return &ExchangeRateResponse{
		ID: r.ID, FromCurrency: r.FromCurrency, ToCurrency: r.ToCurrency,
		Rate: r.Rate.String(), RateDate: r.RateDate.Format("2006-01-02"),
		CreatedAt: r.CreatedAt,
	}
}

type UpsertRateRequest struct {
	FromCurrency string `json:"from_currency"`
	ToCurrency   string `json:"to_currency"`
	Rate         string `json:"rate"`
	RateDate     string `json:"rate_date"`
}

// ── FX Settings ──────────────────────────────────────────────────
