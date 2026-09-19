package domain

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── قیمت‌گذاری ماژولی ─────────────────────────────────────────────
//
// هر ماژول جدا قیمت دارد و جدا خریداری می‌شود. مشتری خرده‌فروش فقط
// انبار و فروش می‌گیرد؛ شرکت متوسط تولید و حقوق هم اضافه می‌کند.
// وابستگی‌ها در دیتابیس‌اند تا انتخاب یک ماژول، پیش‌نیازهایش را
// خودکار به سبد اضافه کند — نه اینکه خطا بدهد.

type ModulePrice struct {
	ModuleCode       string
	ModuleName       string
	Description      string
	MonthlyPrice     decimal.Decimal
	LifetimePrice    *decimal.Decimal
	AnnualSupportFee *decimal.Decimal
	IsCore           bool // اجباری — در سبد قابل حذف نیست
	IsPurchasable    bool
	SortOrder        int
	// Requires — کدهای ماژول پیش‌نیاز (از module_dependencies)
	Requires []string
}

type BillingPeriod struct {
	Code        string
	Name        string
	Months      int
	PriceFactor decimal.Decimal // ماهانه × ضریب = قیمت دوره
	SortOrder   int
}

// DiscountPercent — تخفیف پیش‌پرداخت این دوره نسبت به ماهانه
func (p BillingPeriod) DiscountPercent() decimal.Decimal {
	full := decimal.NewFromInt(int64(p.Months))
	if !full.IsPositive() {
		return decimal.Zero
	}
	saved := full.Sub(p.PriceFactor)
	if !saved.IsPositive() {
		return decimal.Zero
	}
	return saved.Div(full).Mul(decimal.NewFromInt(100)).Round(0)
}

// ── سبد خرید ──────────────────────────────────────────────────────

// QuoteRequest — درخواست محاسبه‌ی قیمت
type QuoteRequest struct {
	ModuleCodes []string
	// PeriodCode — monthly|quarterly|biannual|annual، یا خالی برای lifetime
	PeriodCode string
	Lifetime   bool
	// WithSupport — برای خرید دائمی، پشتیبانی سالانه هم اضافه شود؟
	WithSupport bool
}

type QuoteLine struct {
	ModuleCode  string
	ModuleName  string
	UnitPrice   decimal.Decimal // ماهانه یا دائمی
	LineTotal   decimal.Decimal
	IsCore      bool
	AutoAdded   bool // به‌خاطر وابستگی خودکار اضافه شده
	SupportFee  decimal.Decimal
}

type Quote struct {
	Lines           []QuoteLine
	PeriodCode      string
	PeriodName      string
	Months          int
	Lifetime        bool
	Subtotal        decimal.Decimal // جمع خطوط (بدون پشتیبانی)
	SupportTotal    decimal.Decimal
	Total           decimal.Decimal
	// MonthlyEquivalent — برای مقایسه‌ی دوره‌ها در UI
	MonthlyEquivalent decimal.Decimal
	DiscountPercent   decimal.Decimal
}

// ── اشتراک مستأجر ─────────────────────────────────────────────────

type TenantModuleSubscription struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ModuleCode   string
	BillingType  string // monthly|quarterly|biannual|annual|lifetime|trial
	StartedAt    string
	ExpiresAt    *string
	SupportUntil *string
	IsTrial      bool
	AutoRenew    bool
	IsActive     bool
	PricePaid    *decimal.Decimal
}

type BillingRepository interface {
	ListModulePrices(ctx context.Context) ([]*ModulePrice, error)
	UpdateModulePrice(ctx context.Context, p *ModulePrice) error
	ListBillingPeriods(ctx context.Context) ([]*BillingPeriod, error)
	UpsertBillingPeriod(ctx context.Context, p *BillingPeriod) error
	// ActiveModules — کدهای ماژول فعال یک مستأجر (پایه‌ی کنترل دسترسی)
	ActiveModules(ctx context.Context, tenantID uuid.UUID) ([]string, error)
	ListTenantSubscriptions(ctx context.Context, tenantID uuid.UUID) ([]*TenantModuleSubscription, error)
	GrantModules(ctx context.Context, tenantID uuid.UUID, codes []string, billingType string, months int, withSupport bool, pricePaid decimal.Decimal) error
	RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error
}
