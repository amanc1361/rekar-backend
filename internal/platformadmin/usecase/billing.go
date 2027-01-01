package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ── قیمت‌گذاری ماژولی ─────────────────────────────────────────────

type BillingRepo interface {
	ListModulePrices(ctx context.Context) ([]*domain.ModulePrice, error)
	UpdateModulePrice(ctx context.Context, p *domain.ModulePrice) error
	ListBillingPeriods(ctx context.Context) ([]*domain.BillingPeriod, error)
	UpsertBillingPeriod(ctx context.Context, p *domain.BillingPeriod) error
	GetBillingSettings(ctx context.Context) (*domain.BillingSettings, error)
	UpdateBillingSettings(ctx context.Context, s *domain.BillingSettings) error
	GrantModules(ctx context.Context, tenantID uuid.UUID, codes []string, billingType string, months int, pricePaid decimal.Decimal) error
	RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error
	ModuleExpiries(ctx context.Context, tenantID uuid.UUID) ([]domain.ModuleCoverage, error)
}

type BillingUseCase struct {
	repo    BillingRepo
	onGrant func(tenantID *uuid.UUID) // پس از فعال‌سازی ماژول (خرید/اعطا): پاک‌کردن کش دسترسی و دروازه‌ی اشتراک
}

// OnGrant — اعلان فعال‌سازی ماژول برای پاک‌کردن کش‌ها (تا خرید فوراً برای همه‌ی اعضا اعمال شود)
func (uc *BillingUseCase) OnGrant(fn func(tenantID *uuid.UUID)) { uc.onGrant = fn }

// NotifyGrant invalidates cached access only after a purchase has committed.
func (uc *BillingUseCase) NotifyGrant(tenantID *uuid.UUID) {
	if uc.onGrant != nil {
		uc.onGrant(tenantID)
	}
}

func NewBillingUseCase(r BillingRepo) *BillingUseCase { return &BillingUseCase{repo: r} }

// Catalog — فهرست ماژول‌ها با قیمت و دوره‌ها.
// همین یک پاسخ، کل صفحه‌ی خرید را تغذیه می‌کند.
func (uc *BillingUseCase) Catalog(ctx context.Context) ([]*domain.ModulePrice, []*domain.BillingPeriod, error) {
	mods, err := uc.repo.ListModulePrices(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range mods {
		if strings.EqualFold(m.ModuleCode, domain.BackupModuleCode) {
			// فاز ۱: پشتیبان‌گیری داخل برنامه فروشی نیست (بازنویسی: فاز ۷).
			// حتی اگر ردیف دیتابیس اشتباهی قابل‌خرید شده باشد، کاتالوگ فروش،
			// قیمت‌گذاری لندینگ و موتور قیمت آن را قابل خرید نمی‌بینند.
			m.IsPurchasable = false
		}
	}
	periods, err := uc.repo.ListBillingPeriods(ctx)
	if err != nil {
		return nil, nil, err
	}
	return mods, periods, nil
}

func (uc *BillingUseCase) Settings(ctx context.Context) (*domain.BillingSettings, error) {
	return uc.repo.GetBillingSettings(ctx)
}

func (uc *BillingUseCase) UpdateSettings(ctx context.Context, s *domain.BillingSettings) error {
	if s == nil || s.VATRatePercent.IsNegative() || s.VATRatePercent.GreaterThan(decimal.NewFromInt(100)) {
		return apperror.New("INVALID_INPUT", "نرخ مالیات بر ارزش افزوده باید بین ۰ تا ۱۰۰ درصد باشد", 400)
	}
	return uc.repo.UpdateBillingSettings(ctx, s)
}

// Quote — محاسبه‌ی قیمت سبد با افزودن خودکار پیش‌نیازها
func (uc *BillingUseCase) Quote(ctx context.Context, req domain.QuoteRequest) (*domain.Quote, error) {
	return uc.quote(ctx, uuid.Nil, req)
}

func (uc *BillingUseCase) QuoteForTenant(ctx context.Context, tenantID uuid.UUID, req domain.QuoteRequest) (*domain.Quote, error) {
	return uc.quote(ctx, tenantID, req)
}

func (uc *BillingUseCase) quote(ctx context.Context, tenantID uuid.UUID, req domain.QuoteRequest) (*domain.Quote, error) {
	mods, periods, err := uc.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	var period *domain.BillingPeriod
	if req.PeriodCode == "" {
		req.PeriodCode = "monthly"
	}
	for _, p := range periods {
		if p.Code == req.PeriodCode {
			period = p
			break
		}
	}
	if period == nil || period.Months <= 0 || !period.PriceFactor.IsPositive() {
		return nil, apperror.New("INVALID_PERIOD", "دوره‌ی صورتحساب نامعتبر است", 400)
	}
	byCode := make(map[string]*domain.ModulePrice, len(mods))
	queue := append([]string{}, req.ModuleCodes...)
	for _, m := range mods {
		byCode[m.ModuleCode] = m
		if m.IsCore && m.IsPurchasable {
			queue = append(queue, m.ModuleCode)
		}
	}
	seen := map[string]bool{}
	for len(queue) > 0 {
		code := queue[0]
		queue = queue[1:]
		if seen[code] {
			continue
		}
		seen[code] = true
		m := byCode[code]
		if m == nil || !m.IsPurchasable {
			return nil, apperror.New("MODULE_UNAVAILABLE", "ماژول یا پیش‌نیاز آن در دسترس نیست: "+code, 409)
		}
		queue = append(queue, m.Requires...)
	}
	settings, err := uc.repo.GetBillingSettings(ctx)
	if err != nil {
		return nil, err
	}
	q := domain.BuildQuote(req, mods, period, settings)
	if tenantID != uuid.Nil {
		owned, err := uc.repo.ModuleExpiries(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		coverage := make(map[string]*time.Time, len(owned))
		for _, module := range owned {
			coverage[module.Code] = module.ExpiresAt
		}
		q = domain.BuildTenantQuote(req, mods, period, settings, coverage, time.Now())
	}
	return &q, nil
}

func (uc *BillingUseCase) UpdateModulePrice(ctx context.Context, p *domain.ModulePrice) error {
	if p.ModuleCode == "RETAIL" && p.IsCore {
		return apperror.New("INVALID_INPUT", "نسخه فروشگاهی اختیاری است و باید برای هر شرکت جداگانه انتخاب شود", 400)
	}
	if strings.EqualFold(strings.TrimSpace(p.ModuleCode), domain.BackupModuleCode) && p.IsPurchasable {
		return apperror.New("INVALID_INPUT", "پشتیبان‌گیری داخل برنامه فعلاً قابل فروش نیست و تا بازنویسی کامل آن نباید به‌عنوان امکان قابل خرید عرضه شود", 400)
	}
	if p.ModuleCode == "" {
		return apperror.New("INVALID_INPUT", "کد ماژول الزامی است", 400)
	}
	if p.MonthlyPrice.IsNegative() {
		return apperror.New("INVALID_INPUT", "قیمت نمی‌تواند منفی باشد", 400)
	}
	if p.DiscountPercent.IsNegative() || p.DiscountPercent.GreaterThan(decimal.NewFromInt(100)) {
		return apperror.New("INVALID_INPUT", "تخفیف باید بین ۰ تا ۱۰۰ درصد باشد", 400)
	}
	return uc.repo.UpdateModulePrice(ctx, p)
}

func (uc *BillingUseCase) UpsertPeriod(ctx context.Context, p *domain.BillingPeriod) error {
	if p.Code == "" || p.Months <= 0 || !p.PriceFactor.IsPositive() {
		return apperror.New("INVALID_INPUT", "کد، تعداد ماه و ضریب معتبر الزامی است", 400)
	}
	return uc.repo.UpsertBillingPeriod(ctx, p)
}

// GrantFromQuote — اعطای ماژول‌های یک سبد به مستأجر.
// پیش‌نیازها از طریق Quote خودکار اضافه شده‌اند، پس اینجا همان فهرست
// نهایی اعطا می‌شود و دیگر نیازی به اعتبارسنجی وابستگی نیست.
func (uc *BillingUseCase) GrantFromQuote(
	ctx context.Context, tenantID uuid.UUID, req domain.QuoteRequest,
) (*domain.Quote, error) {
	q, err := uc.Quote(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(q.Lines) == 0 {
		return nil, apperror.New("EMPTY_CART", "هیچ ماژول قابل اعطایی در سبد نیست", 400)
	}
	codes := make([]string, 0, len(q.Lines))
	for _, l := range q.Lines {
		codes = append(codes, l.ModuleCode)
	}
	if err := uc.repo.GrantModules(ctx, tenantID, codes, q.PeriodCode, q.Months, q.Total); err != nil {
		return nil, err
	}
	if uc.onGrant != nil {
		uc.onGrant(&tenantID)
	}
	return q, nil
}

func (uc *BillingUseCase) RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error {
	if err := uc.repo.RevokeModule(ctx, tenantID, code); err != nil {
		return err
	}
	if uc.onGrant != nil {
		uc.onGrant(&tenantID)
	}
	return nil
}
