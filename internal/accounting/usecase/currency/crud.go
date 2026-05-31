// Package currency — مدیریت ارزها و نرخ‌های تبدیل
package currency

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CRUDUseCase struct {
	currencies domain.CurrencyRepository
	fxRepo     domain.FxRepository
}

func NewCRUDUseCase(
	c domain.CurrencyRepository,
	fx domain.FxRepository,
) *CRUDUseCase {
	return &CRUDUseCase{currencies: c, fxRepo: fx}
}

// ── Currencies ───────────────────────────────────────────────────

func (uc *CRUDUseCase) ListCurrencies(ctx context.Context) ([]*domain.Currency, error) {
	return uc.currencies.List(ctx)
}

func (uc *CRUDUseCase) ListTenantCurrencies(ctx context.Context, tenantID uuid.UUID) ([]*domain.Currency, error) {
	return uc.currencies.ListTenantCurrencies(ctx, tenantID)
}

// ── Exchange Rates ───────────────────────────────────────────────

type RateInput struct {
	FromCurrency string
	ToCurrency   string
	Rate         decimal.Decimal
	Date         time.Time
}

func (uc *CRUDUseCase) UpsertRate(
	ctx context.Context, tenantID uuid.UUID, in RateInput,
) error {
	in.FromCurrency = strings.ToUpper(strings.TrimSpace(in.FromCurrency))
	in.ToCurrency = strings.ToUpper(strings.TrimSpace(in.ToCurrency))
	if in.FromCurrency == "" || in.ToCurrency == "" {
		return apperror.New("CURRENCY_REQUIRED", "ارز مبدا و مقصد الزامی است", 400)
	}
	if in.FromCurrency == in.ToCurrency {
		return apperror.New("SAME_CURRENCY", "ارز مبدا و مقصد نمی‌توانند یکسان باشند", 400)
	}
	if !in.Rate.IsPositive() {
		return apperror.New("RATE_INVALID", "نرخ باید بزرگ‌تر از صفر باشد", 400)
	}
	// چک وجود ارزها
	if _, err := uc.currencies.GetByCode(ctx, in.FromCurrency); err != nil {
		return apperror.New("FROM_CURRENCY_NOT_FOUND", "ارز مبدا یافت نشد: "+in.FromCurrency, 400)
	}
	if _, err := uc.currencies.GetByCode(ctx, in.ToCurrency); err != nil {
		return apperror.New("TO_CURRENCY_NOT_FOUND", "ارز مقصد یافت نشد: "+in.ToCurrency, 400)
	}
	return uc.currencies.UpsertRate(ctx, tenantID, in.FromCurrency, in.ToCurrency, in.Rate, in.Date)
}

func (uc *CRUDUseCase) ListRates(
	ctx context.Context, tenantID uuid.UUID,
	fromCur, toCur *string, fromDate, toDate *time.Time,
) ([]*domain.ExchangeRate, error) {
	return uc.currencies.ListRates(ctx, tenantID, fromCur, toCur, fromDate, toDate)
}

func (uc *CRUDUseCase) DeleteRate(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.currencies.DeleteRate(ctx, tenantID, id)
}

func (uc *CRUDUseCase) GetRate(
	ctx context.Context, tenantID uuid.UUID, from, to string, asOf time.Time,
) (decimal.Decimal, error) {
	return uc.currencies.GetExchangeRate(ctx, tenantID, from, to, asOf)
}

// ── FX Settings ──────────────────────────────────────────────────

func (uc *CRUDUseCase) GetFxSettings(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.FxSettings, error) {
	return uc.fxRepo.GetSettings(ctx, tenantID)
}

func (uc *CRUDUseCase) UpdateFxSettings(
	ctx context.Context, tenantID uuid.UUID, settings *domain.FxSettings,
) error {
	// اگر rate_source خالی است، manual
	if settings.RateSource == "" {
		settings.RateSource = "manual"
	}
	// چک قابل قبول بودن
	switch settings.RateSource {
	case "manual", "cbi", "tgju":
	default:
		return apperror.New("INVALID_RATE_SOURCE",
			"منبع نرخ نامعتبر است. مقادیر مجاز: manual, cbi, tgju", 400)
	}
	return uc.fxRepo.UpdateSettings(ctx, tenantID, settings)
}

// ── FC Balances Report ───────────────────────────────────────────

func (uc *CRUDUseCase) GetForeignBalances(
	ctx context.Context, tenantID, fyID uuid.UUID, asOf time.Time,
) ([]*domain.CurrencyBalance, error) {
	return uc.fxRepo.GetForeignCurrencyBalances(ctx, tenantID, fyID, asOf)
}
