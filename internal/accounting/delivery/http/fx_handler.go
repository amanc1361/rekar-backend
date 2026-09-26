package http

import (
	"net/http"
	"time"

	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Currencies
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCurrencies(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var (
		cs  []*domain.Currency
		err error
	)
	if r.URL.Query().Get("scope") == "tenant" {
		cs, err = h.currencyCRUD.ListTenantCurrencies(r.Context(), tenantID)
	} else {
		cs, err = h.currencyCRUD.ListCurrencies(r.Context())
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CurrencyResponse, len(cs))
	for i, c := range cs {
		out[i] = dto.ToCurrencyResponse(c)
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════
// Exchange Rates
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListExchangeRates(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var fromCur, toCur *string
	if s := q.Get("from"); s != "" {
		fromCur = &s
	}
	if s := q.Get("to"); s != "" {
		toCur = &s
	}

	var fromDate, toDate *time.Time
	if s := q.Get("from_date"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err == nil {
			fromDate = &t
		}
	}
	if s := q.Get("to_date"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err == nil {
			toDate = &t
		}
	}

	rates, err := h.currencyCRUD.ListRates(r.Context(), tenantID, fromCur, toCur, fromDate, toDate)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]*dto.ExchangeRateResponse, len(rates))
	for i, rate := range rates {
		out[i] = dto.ToExchangeRateResponse(rate)
	}
	response.OK(w, out)
}

func (h *Handler) UpsertExchangeRate(w http.ResponseWriter, r *http.Request) {
	var req dto.UpsertRateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	rate, err := decimal.NewFromString(req.Rate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_RATE", "نرخ نامعتبر", 400))
		return
	}
	rateDate, err := time.Parse("2006-01-02", req.RateDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر", 400))
		return
	}

	if err := h.currencyCRUD.UpsertRate(r.Context(), tenantID, currency.RateInput{
		FromCurrency: req.FromCurrency, ToCurrency: req.ToCurrency,
		Rate: rate, Date: rateDate,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"saved": true})
}

func (h *Handler) DeleteExchangeRate(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.currencyCRUD.DeleteRate(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// FX Settings
// ════════════════════════════════════════════════════════════════

// ════════════════════════════════════════════════════════════════
// Foreign Currency Balances
// ════════════════════════════════════════════════════════════════

// ════════════════════════════════════════════════════════════════
// FX Revaluation
// ════════════════════════════════════════════════════════════════
