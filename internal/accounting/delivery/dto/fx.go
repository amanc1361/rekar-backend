package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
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

type FxSettingsResponse struct {
	BaseCurrency    string     `json:"base_currency"`
	FxGainAccountID *uuid.UUID `json:"fx_gain_account_id"`
	FxLossAccountID *uuid.UUID `json:"fx_loss_account_id"`
	RateSource      string     `json:"rate_source"`
}

func ToFxSettingsResponse(s *domain.FxSettings) *FxSettingsResponse {
	return &FxSettingsResponse{
		BaseCurrency:    s.BaseCurrency,
		FxGainAccountID: s.FxGainAccountID,
		FxLossAccountID: s.FxLossAccountID,
		RateSource:      s.RateSource,
	}
}

type UpdateFxSettingsRequest struct {
	FxGainAccountID *uuid.UUID `json:"fx_gain_account_id"`
	FxLossAccountID *uuid.UUID `json:"fx_loss_account_id"`
	RateSource      string     `json:"rate_source"`
}

// ── Currency Balance ─────────────────────────────────────────────

type CurrencyBalanceResponse struct {
	AccountID    uuid.UUID `json:"account_id"`
	AccountCode  string    `json:"account_code"`
	AccountName  string    `json:"account_name"`
	CurrencyCode string    `json:"currency_code"`
	FCBalance    string    `json:"fc_balance"`
	IRRBalance   string    `json:"irr_balance"`
	AvgRate      string    `json:"avg_rate"`
}

func ToCurrencyBalanceResponse(b *domain.CurrencyBalance) *CurrencyBalanceResponse {
	return &CurrencyBalanceResponse{
		AccountID: b.AccountID, AccountCode: b.AccountCode, AccountName: b.AccountName,
		CurrencyCode: b.CurrencyCode,
		FCBalance:    b.FCBalance.String(),
		IRRBalance:   b.IRRBalance.String(),
		AvgRate:      b.AvgRate.String(),
	}
}

// ── Revaluation ──────────────────────────────────────────────────

type FxRevaluationLineResponse struct {
	ID            uuid.UUID `json:"id"`
	AccountID     uuid.UUID `json:"account_id"`
	AccountCode   string    `json:"account_code"`
	AccountName   string    `json:"account_name"`
	CurrencyCode  string    `json:"currency_code"`
	FCBalance     string    `json:"fc_balance"`
	OldIRRBalance string    `json:"old_irr_balance"`
	NewRate       string    `json:"new_rate"`
	NewIRRBalance string    `json:"new_irr_balance"`
	Difference    string    `json:"difference"`
}

func ToFxLineResponse(l *domain.FxRevaluationLine) *FxRevaluationLineResponse {
	return &FxRevaluationLineResponse{
		ID: l.ID, AccountID: l.AccountID,
		AccountCode: l.AccountCode, AccountName: l.AccountName,
		CurrencyCode:  l.CurrencyCode,
		FCBalance:     l.FCBalance.String(),
		OldIRRBalance: l.OldIRRBalance.String(),
		NewRate:       l.NewRate.String(),
		NewIRRBalance: l.NewIRRBalance.String(),
		Difference:    l.Difference.String(),
	}
}

type FxRevaluationResponse struct {
	ID              uuid.UUID                    `json:"id"`
	FiscalYearID    uuid.UUID                    `json:"fiscal_year_id"`
	RevaluationDate string                       `json:"revaluation_date"`
	RatesSnapshot   map[string]string            `json:"rates_snapshot"`
	TotalGain       string                       `json:"total_gain"`
	TotalLoss       string                       `json:"total_loss"`
	NetAmount       string                       `json:"net_amount"`
	JournalEntryID  *uuid.UUID                   `json:"journal_entry_id,omitempty"`
	Status          string                       `json:"status"`
	Notes           string                       `json:"notes"`
	CreatedAt       time.Time                    `json:"created_at"`
	ExecutedAt      *time.Time                   `json:"executed_at,omitempty"`
	Lines           []*FxRevaluationLineResponse `json:"lines,omitempty"`
}

func ToFxRevaluationResponse(r *domain.FxRevaluation) *FxRevaluationResponse {
	snap := map[string]string{}
	for k, v := range r.RatesSnapshot {
		snap[k] = v.String()
	}
	out := &FxRevaluationResponse{
		ID: r.ID, FiscalYearID: r.FiscalYearID,
		RevaluationDate: r.RevaluationDate.Format("2006-01-02"),
		RatesSnapshot:   snap,
		TotalGain:       r.TotalGain.String(),
		TotalLoss:       r.TotalLoss.String(),
		NetAmount:       r.NetAmount.String(),
		JournalEntryID:  r.JournalEntryID,
		Status:          string(r.Status),
		Notes:           r.Notes,
		CreatedAt:       r.CreatedAt,
		ExecutedAt:      r.ExecutedAt,
	}
	for _, l := range r.Lines {
		out.Lines = append(out.Lines, ToFxLineResponse(l))
	}
	return out
}

type PreviewRevaluationRequest struct {
	FiscalYearID    uuid.UUID         `json:"fiscal_year_id"`
	RevaluationDate string            `json:"revaluation_date"`
	Rates           map[string]string `json:"rates"` // {"USD": "85000", "EUR": "92000"}
}

func (r *PreviewRevaluationRequest) ParseRates() (map[string]decimal.Decimal, error) {
	out := map[string]decimal.Decimal{}
	for k, v := range r.Rates {
		d, err := decimal.NewFromString(v)
		if err != nil {
			return nil, err
		}
		out[k] = d
	}
	return out, nil
}

type CreateRevaluationRequest struct {
	FiscalYearID    uuid.UUID         `json:"fiscal_year_id"`
	RevaluationDate string            `json:"revaluation_date"`
	Rates           map[string]string `json:"rates"`
	Notes           string            `json:"notes"`
}
