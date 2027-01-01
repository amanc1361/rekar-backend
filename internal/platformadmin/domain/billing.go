package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── قیمت‌گذاری ماژولی ─────────────────────────────────────────────
//
// هر ماژول جدا قیمت دارد و جدا خریداری می‌شود. مشتری خرده‌فروش فقط
// انبار و فروش می‌گیرد؛ شرکت متوسط تولید و حقوق هم اضافه می‌کند.
// وابستگی‌ها در دیتابیس‌اند تا انتخاب یک ماژول، پیش‌نیازهایش را
// خودکار به سبد اضافه کند — نه اینکه خطا بدهد.

// BackupModuleCode — پشتیبان‌گیری داخل برنامه. فاز ۱: این قابلیت ناقص است
// (بازنویسی‌اش فاز ۷ است) و نباید فروخته یا تبلیغ شود؛ در کاتالوگ عمومی
// نمایش داده نمی‌شود و قابل خرید نیست، حتی اگر ردیف قیمتش در دیتابیس
// اشتباهی قابل‌خرید علامت خورده باشد. دسترسی فعلی شرکت‌ها دست‌نخورده
// می‌ماند: ماژول فعال و غیرفروشی (پایه) است و مجوزهایش حذف نمی‌شوند.
const BackupModuleCode = "BACKUP"

type ModulePrice struct {
	ModuleCode   string
	ModuleName   string
	Description  string
	MonthlyPrice decimal.Decimal
	// DiscountPercent — تخفیف ثابت ماژول (درصد، روی قیمت دوره)
	DiscountPercent decimal.Decimal
	IsCore          bool // اجباری — در سبد قابل حذف نیست
	IsPurchasable   bool
	SortOrder       int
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

// BillingSettings is the single, platform-wide tax policy applied to every
// module quote. RatePercent is kept as a decimal so administrators can use
// rates such as 9.5 without a deployment.
type BillingSettings struct {
	VATEnabled     bool
	VATRatePercent decimal.Decimal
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
	// PeriodCode — monthly|quarterly|biannual|annual
	PeriodCode string
}

type QuoteLine struct {
	ModuleCode string
	ModuleName string
	UnitPrice  decimal.Decimal // قیمت ماهانه
	LineTotal  decimal.Decimal // ماهانه × ضریب دوره × (۱ − تخفیف ماژول)
	IsCore     bool
	AutoAdded  bool // به‌خاطر وابستگی خودکار اضافه شده
	// ModuleDiscount — درصد تخفیف خود ماژول
	ModuleDiscount decimal.Decimal
	// ExistingUntil is the currently paid coverage; nil with Covered=true means lifetime.
	ExistingUntil *time.Time
	GrantUntil    *time.Time
	Covered       bool
}

type ModuleCoverage struct {
	Code      string
	ExpiresAt *time.Time
	IsTrial   bool
}

type ModuleGrant struct {
	Code      string          `json:"code"`
	ExpiresAt time.Time       `json:"expires_at"`
	PricePaid decimal.Decimal `json:"price_paid"`
}

type Quote struct {
	Lines          []QuoteLine
	PeriodCode     string
	PeriodName     string
	Months         int
	Subtotal       decimal.Decimal // جمع خطوط
	VATEnabled     bool
	VATRatePercent decimal.Decimal
	VATAmount      decimal.Decimal
	Total          decimal.Decimal
	// MonthlyEquivalent — برای مقایسه‌ی دوره‌ها در UI
	MonthlyEquivalent decimal.Decimal
	DiscountPercent   decimal.Decimal
}

// ── اشتراک مستأجر ─────────────────────────────────────────────────

type TenantModuleSubscription struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ModuleCode  string
	BillingType string // monthly|quarterly|biannual|annual|trial
	StartedAt   string
	ExpiresAt   *string
	IsTrial     bool
	IsActive    bool
	PricePaid   *decimal.Decimal
}

type BillingRepository interface {
	ListModulePrices(ctx context.Context) ([]*ModulePrice, error)
	UpdateModulePrice(ctx context.Context, p *ModulePrice) error
	ListBillingPeriods(ctx context.Context) ([]*BillingPeriod, error)
	UpsertBillingPeriod(ctx context.Context, p *BillingPeriod) error
	GetBillingSettings(ctx context.Context) (*BillingSettings, error)
	UpdateBillingSettings(ctx context.Context, s *BillingSettings) error
	// ActiveModules — کدهای ماژول فعال یک مستأجر (پایه‌ی کنترل دسترسی)
	ActiveModules(ctx context.Context, tenantID uuid.UUID) ([]string, error)
	ListTenantSubscriptions(ctx context.Context, tenantID uuid.UUID) ([]*TenantModuleSubscription, error)
	GrantModules(ctx context.Context, tenantID uuid.UUID, codes []string, billingType string, months int, pricePaid decimal.Decimal) error
	RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error
}
