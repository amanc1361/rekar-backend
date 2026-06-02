package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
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

func (h *Handler) GetFxSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.currencyCRUD.GetFxSettings(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFxSettingsResponse(s))
}

func (h *Handler) UpdateFxSettings(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateFxSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	s := &domain.FxSettings{
		FxGainAccountID: req.FxGainAccountID,
		FxLossAccountID: req.FxLossAccountID,
		RateSource:      req.RateSource,
	}
	if err := h.currencyCRUD.UpdateFxSettings(r.Context(), tenantID, s); err != nil {
		response.Error(w, err)
		return
	}

	// خواندن مجدد برای پاسخ
	updated, _ := h.currencyCRUD.GetFxSettings(r.Context(), tenantID)
	response.OK(w, dto.ToFxSettingsResponse(updated))
}

// ════════════════════════════════════════════════════════════════
// Foreign Currency Balances
// ════════════════════════════════════════════════════════════════

func (h *Handler) GetForeignBalances(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fiscal_year_id نامعتبر", 400))
		return
	}
	var asOf time.Time
	if s := q.Get("as_of"); s != "" {
		asOf, err = time.Parse("2006-01-02", s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "as_of نامعتبر", 400))
			return
		}
	} else {
		asOf = time.Now()
	}

	balances, err := h.currencyCRUD.GetForeignBalances(r.Context(), tenantID, fyID, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]*dto.CurrencyBalanceResponse, len(balances))
	for i, b := range balances {
		out[i] = dto.ToCurrencyBalanceResponse(b)
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════
// FX Revaluation
// ════════════════════════════════════════════════════════════════

func (h *Handler) PreviewFxRevaluation(w http.ResponseWriter, r *http.Request) {
	var req dto.PreviewRevaluationRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	revDate, err := time.Parse("2006-01-02", req.RevaluationDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر", 400))
		return
	}
	rates, err := req.ParseRates()
	if err != nil {
		response.Error(w, apperror.New("INVALID_RATES", "نرخ‌ها نامعتبر", 400))
		return
	}

	rev, err := h.fxRevaluation.Preview(r.Context(), tenantID, req.FiscalYearID, revDate, rates)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFxRevaluationResponse(rev))
}

func (h *Handler) CreateFxRevaluation(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateRevaluationRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	revDate, err := time.Parse("2006-01-02", req.RevaluationDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر", 400))
		return
	}
	rates := map[string]decimal.Decimal{}
	for k, v := range req.Rates {
		d, e := decimal.NewFromString(v)
		if e != nil {
			response.Error(w, apperror.New("INVALID_RATE", "نرخ نامعتبر: "+k, 400))
			return
		}
		rates[k] = d
	}

	rev, je, err := h.fxRevaluation.CreateAndExecute(r.Context(), &domain.CreateFxRevaluationInput{
		TenantID:        tenantID,
		FiscalYearID:    req.FiscalYearID,
		RevaluationDate: revDate,
		Rates:           rates,
		Notes:           req.Notes,
		CreatedBy:       userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, map[string]any{
		"revaluation":      dto.ToFxRevaluationResponse(rev),
		"journal_entry_id": je.ID,
		"document_number":  je.DocumentNumber,
	})
}

func (h *Handler) ListFxRevaluations(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fiscal_year_id نامعتبر", 400))
		return
	}
	revs, err := h.fxRevaluation.List(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.FxRevaluationResponse, len(revs))
	for i, rv := range revs {
		out[i] = dto.ToFxRevaluationResponse(rv)
	}
	response.OK(w, out)
}

func (h *Handler) GetFxRevaluation(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	rev, err := h.fxRevaluation.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFxRevaluationResponse(rev))
}

func (h *Handler) CancelFxRevaluation(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.fxRevaluation.Cancel(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"cancelled": true})
}
