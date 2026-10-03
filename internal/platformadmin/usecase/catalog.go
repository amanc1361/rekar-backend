package usecase

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	subdomain "github.com/saas-accounting/backend/internal/subscription/domain"
)

// CatalogUseCase — مدیریت پلن‌ها، ماژول‌ها و وضعیت کاربران
type CatalogUseCase struct {
	onChange func(tenantID *uuid.UUID) // تازه‌سازی کش دسترسی‌های اعمال‌شده
	plans    subdomain.PlanRepository
	catalog  domain.CatalogRepository
	billing  *BillingUseCase // SetBilling — قیمت‌گذاری ماژولی (nil-safe)
}

func NewCatalogUseCase(plans subdomain.PlanRepository, catalog domain.CatalogRepository) *CatalogUseCase {
	return &CatalogUseCase{plans: plans, catalog: catalog}
}

// ── Modules ──────────────────────────────────────────────────────

func (uc *CatalogUseCase) ListModules(ctx context.Context) ([]*domain.Module, error) {
	return uc.catalog.ListModules(ctx)
}

// ── Users ────────────────────────────────────────────────────────

func (uc *CatalogUseCase) SetUserActive(ctx context.Context, userID uuid.UUID, active bool) error {
	return uc.catalog.SetUserActive(ctx, userID, active)
}

// SetModuleActive — فعال/غیرفعال‌کردن سراسری یک ماژول برای همه‌ی شرکت‌ها
func (uc *CatalogUseCase) SetModuleActive(ctx context.Context, moduleCode string, active bool) error {
	if err := uc.catalog.SetModuleActive(ctx, moduleCode, active); err != nil {
		return err
	}
	uc.changed(nil)
	return nil
}

// SetFeatureActive — فعال/غیرفعال‌کردن سراسری یک زیرمجموعه برای همه‌ی شرکت‌ها
func (uc *CatalogUseCase) SetFeatureActive(ctx context.Context, featureID uuid.UUID, active bool) error {
	if err := uc.catalog.SetFeatureActive(ctx, featureID, active); err != nil {
		return err
	}
	uc.changed(nil)
	return nil
}

// ── Plans ────────────────────────────────────────────────────────

// planToItem — تبدیل subscription.Plan به domain.PlanItem با باز کردن limits
func planToItem(p *subdomain.Plan) *domain.PlanItem {
	limits := map[string]any{}
	if len(p.Limits) > 0 {
		_ = json.Unmarshal(p.Limits, &limits)
	}

	// استخراج modules
	var modules []string
	if raw, ok := limits["modules"]; ok {
		if arr, ok := raw.([]any); ok {
			for _, v := range arr {
				if s, ok := v.(string); ok {
					modules = append(modules, s)
				}
			}
		}
	}
	if modules == nil {
		modules = []string{}
	}

	// استخراج features (زیرمجموعه‌های شامل پلن)
	var features []string
	if raw, ok := limits["features"]; ok {
		if arr, ok := raw.([]any); ok {
			for _, v := range arr {
				if s, ok := v.(string); ok {
					features = append(features, s)
				}
			}
		}
	}
	if features == nil {
		features = []string{}
	}

	// استخراج max_users
	maxUsers := 0
	if raw, ok := limits["max_users"]; ok {
		if f, ok := raw.(float64); ok {
			maxUsers = int(f)
		}
	}

	// محاسبه قیمت نهایی پس از تخفیف
	finalPrice := p.PriceIRR
	if p.DiscountPercent > 0 {
		finalPrice = int64(float64(p.PriceIRR) * (1 - p.DiscountPercent/100))
	}

	return &domain.PlanItem{
		ID:              p.ID,
		Code:            p.Code,
		Name:            p.Name,
		Description:     p.Description,
		DurationDays:    p.DurationDays,
		PriceIRR:        p.PriceIRR,
		DiscountPercent: p.DiscountPercent,
		FinalPrice:      finalPrice,
		IsActive:        p.IsActive,
		Modules:         modules,
		Features:        features,
		MaxUsers:        maxUsers,
		Limits:          limits,
		DisplayOrder:    p.DisplayOrder,
		CreatedAt:       p.CreatedAt,
	}
}

func (uc *CatalogUseCase) ListPlans(ctx context.Context) ([]*domain.PlanItem, error) {
	plans, err := uc.plans.List(ctx, false) // شامل غیرفعال‌ها هم
	if err != nil {
		return nil, err
	}
	out := make([]*domain.PlanItem, 0, len(plans))
	for _, p := range plans {
		out = append(out, planToItem(p))
	}
	return out, nil
}

func (uc *CatalogUseCase) GetPlan(ctx context.Context, id uuid.UUID) (*domain.PlanItem, error) {
	p, err := uc.plans.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return planToItem(p), nil
}

// PlanInput — ورودی ایجاد/ویرایش پلن
type PlanInput struct {
	Code            string
	Name            string
	Description     string
	DurationDays    int
	PriceIRR        int64
	DiscountPercent float64
	IsActive        bool
	Modules         []string
	Features        []string
	MaxUsers        int
	DisplayOrder    int
}

// buildLimits — ساخت JSON limits از ماژول‌ها، زیرمجموعه‌ها و max_users
func buildLimits(modules, features []string, maxUsers int) ([]byte, error) {
	if modules == nil {
		modules = []string{}
	}
	if features == nil {
		features = []string{}
	}
	limits := map[string]any{
		"modules":   modules,
		"features":  features,
		"max_users": maxUsers,
	}
	return json.Marshal(limits)
}

func (uc *CatalogUseCase) CreatePlan(ctx context.Context, in PlanInput) (*domain.PlanItem, error) {
	code := strings.TrimSpace(strings.ToLower(in.Code))
	if code == "" {
		return nil, apperror.New("INVALID_CODE", "کد پلن الزامی است", 400)
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام پلن الزامی است", 400)
	}
	if in.DurationDays <= 0 {
		return nil, apperror.New("INVALID_DURATION", "مدت اشتراک باید بیشتر از صفر باشد", 400)
	}
	if in.DiscountPercent < 0 || in.DiscountPercent > 100 {
		return nil, apperror.New("INVALID_DISCOUNT", "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد", 400)
	}

	// چک یکتا بودن code
	if existing, _ := uc.plans.GetByCode(ctx, code); existing != nil {
		return nil, apperror.New("CODE_TAKEN", "پلنی با این کد قبلاً وجود دارد", 409)
	}

	limits, err := buildLimits(in.Modules, in.Features, in.MaxUsers)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	p := &subdomain.Plan{
		ID:              uuid.New(),
		Code:            code,
		Name:            strings.TrimSpace(in.Name),
		Description:     in.Description,
		DurationDays:    in.DurationDays,
		PriceIRR:        in.PriceIRR,
		DiscountPercent: in.DiscountPercent,
		IsActive:        in.IsActive,
		Limits:          limits,
		DisplayOrder:    in.DisplayOrder,
	}
	if err := uc.plans.Create(ctx, p); err != nil {
		return nil, err
	}
	return planToItem(p), nil
}

func (uc *CatalogUseCase) UpdatePlan(ctx context.Context, id uuid.UUID, in PlanInput) (*domain.PlanItem, error) {
	p, err := uc.plans.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام پلن الزامی است", 400)
	}
	if in.DurationDays <= 0 {
		return nil, apperror.New("INVALID_DURATION", "مدت اشتراک باید بیشتر از صفر باشد", 400)
	}
	if in.DiscountPercent < 0 || in.DiscountPercent > 100 {
		return nil, apperror.New("INVALID_DISCOUNT", "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد", 400)
	}

	limits, err := buildLimits(in.Modules, in.Features, in.MaxUsers)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// code تغییر نمی‌کند (یکتا و ممکن است در جای دیگر reference شده باشد)
	p.Name = strings.TrimSpace(in.Name)
	p.Description = in.Description
	p.DurationDays = in.DurationDays
	p.PriceIRR = in.PriceIRR
	p.DiscountPercent = in.DiscountPercent
	p.IsActive = in.IsActive
	p.Limits = limits
	p.DisplayOrder = in.DisplayOrder

	if err := uc.plans.Update(ctx, p); err != nil {
		return nil, err
	}
	return planToItem(p), nil
}

func (uc *CatalogUseCase) DeletePlan(ctx context.Context, id uuid.UUID) error {
	// جلوگیری از حذف پلنی که مشترک دارد
	hasSubs, err := uc.catalog.PlanHasSubscribers(ctx, id)
	if err != nil {
		return err
	}
	if hasSubs {
		return apperror.New("PLAN_IN_USE",
			"این پلن مشترک دارد و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	return uc.plans.Delete(ctx, id)
}

// ── Module Features & Tenant Overrides (000059) ──────────────────

// normalizeModuleCode — نگاشت کدهای ناهمگون پلن به کد canonical جدول modules.
// پلن‌های قدیمی از کدهای متنی ("accounting") و جدیدها از کد کوتاه ("ACC") استفاده می‌کنند.
func normalizeModuleCode(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	switch c {
	case "acc", "accounting":
		return "ACC"
	case "sal", "sales", "pur", "purchases", "purchase", "store":
		return "SAL" // فروشگاه: خرید و فروش یک ماژول‌اند
	case "inv", "inventory":
		return "INV"
	case "csh", "cash", "treasury":
		return "TREASURY"
	case "prd", "production", "manufacturing":
		return "PRD"
	case "pay", "payroll":
		return "PAY"
	case "fa", "fixed_assets", "fixedassets":
		return "FA"
	default:
		return strings.ToUpper(c)
	}
}

func (uc *CatalogUseCase) ListFeatures(ctx context.Context) ([]*domain.ModuleFeature, error) {
	return uc.catalog.ListFeatures(ctx)
}

func (uc *CatalogUseCase) ListTenantOverrides(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantModuleOverride, error) {
	return uc.catalog.ListTenantOverrides(ctx, tenantID)
}

// SetOverride — روشن/خاموش کردن یک ماژول یا زیرمجموعه برای یک شرکت
func (uc *CatalogUseCase) SetOverride(ctx context.Context, o *domain.TenantModuleOverride) error {
	o.ModuleCode = strings.TrimSpace(o.ModuleCode)
	if o.ModuleCode == "" {
		return apperror.New("INVALID_MODULE", "کد ماژول الزامی است", 400)
	}
	if err := uc.catalog.UpsertOverride(ctx, o); err != nil {
		return err
	}
	uc.changed(&o.TenantID)
	return nil
}

// ClearOverride — حذف override و بازگشت به رفتار پلن
func (uc *CatalogUseCase) ClearOverride(ctx context.Context, tenantID uuid.UUID, moduleCode, featureCode string) error {
	if err := uc.catalog.DeleteOverride(ctx, tenantID, strings.TrimSpace(moduleCode), strings.TrimSpace(featureCode)); err != nil {
		return err
	}
	uc.changed(&tenantID)
	return nil
}

// EffectiveModules — وضعیت نهایی ماژول‌ها و زیرمجموعه‌ها برای یک شرکت.
// منطق:
//
//	پایه = ماژول‌های پلن (نرمال‌شده). اگر پلن خالی بود (trial/بدون پلن) → همه‌ی ماژول‌ها روشن.
//	سپس override های شرکت اعمال می‌شوند (بالاترین اولویت): می‌توانند روشن یا خاموش کنند.
//	زیرمجموعه‌ها به‌صورت پیش‌فرض با ماژولِ والدشان روشن‌اند، مگر override خاموششان کند.
func (uc *CatalogUseCase) EffectiveModules(ctx context.Context, tenantID uuid.UUID) ([]*domain.EffectiveModule, error) {
	modules, err := uc.catalog.ListModules(ctx)
	if err != nil {
		return nil, err
	}
	features, err := uc.catalog.ListFeatures(ctx)
	if err != nil {
		return nil, err
	}
	overrides, err := uc.catalog.ListTenantOverrides(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	planModulesRaw, err := uc.catalog.TenantPlanModules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	planFeaturesRaw, err := uc.catalog.TenantPlanFeatures(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// مجموعه‌ی ماژول‌های پلن (نرمال‌شده)
	planSet := map[string]bool{}
	for _, m := range planModulesRaw {
		planSet[normalizeModuleCode(m)] = true
	}
	planEmpty := len(planSet) == 0 // trial یا بدون پلن → همه روشن

	// مجموعه‌ی زیرمجموعه‌های شامل پلن. خالی = پلن محدودیت زیرمجموعه ندارد.
	planFeatureSet := map[string]bool{}
	for _, f := range planFeaturesRaw {
		planFeatureSet[f] = true
	}
	planFeaturesEmpty := len(planFeatureSet) == 0

	// override ها به‌تفکیک: کلید "MODULE" برای ماژول، "MODULE|FEATURE" برای زیرمجموعه
	moduleOverride := map[string]bool{}
	featureOverride := map[string]bool{}
	for _, o := range overrides {
		if o.FeatureCode == "" {
			moduleOverride[o.ModuleCode] = o.IsEnabled
		} else {
			featureOverride[o.FeatureCode] = o.IsEnabled
		}
	}

	// گروه‌بندی زیرمجموعه‌ها per ماژول
	featByModule := map[string][]*domain.ModuleFeature{}
	for _, f := range features {
		featByModule[f.ModuleCode] = append(featByModule[f.ModuleCode], f)
	}

	out := make([]*domain.EffectiveModule, 0, len(modules))
	for _, m := range modules {
		if !m.IsActive {
			// ماژول سراسری خاموش: برای همه خاموش (override هم روشنش نمی‌کند). پیش‌تر از خروجی حذف می‌شد و
			// منو «نبودن» را روشن می‌فهمید؛ زیرمجموعه‌هایش گزارش نمی‌شوند چون دروازه‌ی ماژول همه را می‌بندد.
			out = append(out, &domain.EffectiveModule{Code: m.Code, Name: m.Name, Enabled: false, Source: "global_off", Features: []domain.EffectiveFeature{}})
			continue
		}
		// تصمیم ماژول
		enabled := planEmpty || planSet[m.Code]
		source := "plan"
		if !m.IsSellable { // ماژول پایه‌ی رایگان (مثل سامانه مالیاتی): برای همه روشن، مگر تنظیم دستی خاموشش کند
			enabled, source = true, "core"
		}
		if ov, ok := moduleOverride[m.Code]; ok {
			enabled = ov
			source = "override"
		} else if !enabled {
			source = "default_off"
		}

		em := &domain.EffectiveModule{
			Code: m.Code, Name: m.Name, Enabled: enabled, Source: source,
			Features: []domain.EffectiveFeature{},
		}
		// زیرمجموعه‌ها فقط وقتی معنا دارند که ماژول روشن باشد
		for _, f := range featByModule[m.Code] {
			if !f.IsActive { // زیرمجموعه‌ی سراسری خاموش: برای همه خاموش
				em.Features = append(em.Features, domain.EffectiveFeature{FeatureCode: f.FeatureCode, Name: f.Name, Enabled: false, Source: "global_off"})
				continue
			}
			// پایه: زیرمجموعه با ماژول روشن است، مگر پلن محدودیت زیرمجموعه داشته باشد.
			// اگر پلن لیست features دارد (غیرخالی) و این زیرمجموعه در آن نیست → خاموش.
			fEnabled := enabled
			if enabled && !planEmpty && !planFeaturesEmpty && !planFeatureSet[f.FeatureCode] {
				fEnabled = false
			}
			fSource := "plan"
			if ov, ok := featureOverride[f.FeatureCode]; ok {
				fEnabled = ov && enabled // حتی override نمی‌تواند زیرمجموعه را وقتی ماژول خاموش است روشن کند
				fSource = "override"
			} else if !fEnabled {
				fSource = "default_off"
			}
			em.Features = append(em.Features, domain.EffectiveFeature{
				FeatureCode: f.FeatureCode, Name: f.Name, Enabled: fEnabled, Source: fSource,
			})
		}
		out = append(out, em)
	}
	return out, nil
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// PublicCatalog — داده‌ی موردنیاز صفحه‌ی لندینگ (بدون auth):
// فقط ماژول‌های قابل‌فروشِ فعال به‌همراه زیرماژول‌های فعال، و پلن‌های فعال.
func (uc *CatalogUseCase) PublicCatalog(ctx context.Context) (*PublicCatalogResult, error) {
	modules, err := uc.catalog.ListModules(ctx)
	if err != nil {
		return nil, err
	}
	features, err := uc.catalog.ListFeatures(ctx)
	if err != nil {
		return nil, err
	}
	plans, err := uc.ListPlans(ctx)
	if err != nil {
		return nil, err
	}

	featByModule := map[string][]*domain.ModuleFeature{}
	for _, f := range features {
		if !f.IsActive {
			continue
		}
		featByModule[f.ModuleCode] = append(featByModule[f.ModuleCode], f)
	}

	outModules := make([]*PublicModule, 0, len(modules))
	for _, m := range modules {
		if !m.IsActive { // ماژول خاموشِ سراسری در لندینگ نمایش داده نمی‌شود
			continue
		}
		feats := featByModule[m.Code]
		if feats == nil {
			feats = []*domain.ModuleFeature{}
		}
		outModules = append(outModules, &PublicModule{Module: m, Features: feats})
	}

	// قیمت‌گذاری ماژولی — فقط ماژول‌های قابل خرید
	var pricing []*PublicModulePrice
	var periods []*PublicPeriod
	if uc.billing != nil {
		if mods, pers, perr := uc.billing.Catalog(ctx); perr == nil {
			for _, m := range mods {
				if !m.IsPurchasable {
					continue
				}
				e := &PublicModulePrice{
					Code: m.ModuleCode, Name: m.ModuleName, Description: m.Description,
					MonthlyPrice: m.MonthlyPrice.String(), IsCore: m.IsCore,
					Requires: m.Requires,
				}
				if e.Requires == nil {
					e.Requires = []string{}
				}
				if m.LifetimePrice != nil {
					v := m.LifetimePrice.String()
					e.LifetimePrice = &v
				}
				if m.AnnualSupportFee != nil {
					v := m.AnnualSupportFee.String()
					e.AnnualSupportFee = &v
				}
				pricing = append(pricing, e)
			}
			for _, p := range pers {
				periods = append(periods, &PublicPeriod{
					Code: p.Code, Name: p.Name, Months: p.Months,
					DiscountPercent: p.DiscountPercent().String(),
				})
			}
		}
	}
	if pricing == nil {
		pricing = []*PublicModulePrice{}
	}
	if periods == nil {
		periods = []*PublicPeriod{}
	}

	activePlans := make([]*domain.PlanItem, 0, len(plans))
	for _, p := range plans {
		if p.IsActive {
			activePlans = append(activePlans, p)
		}
	}

	return &PublicCatalogResult{Modules: outModules, Plans: activePlans, Pricing: pricing, Periods: periods}, nil
}

// SetFeaturePrice — تعیین قیمت و تخفیف یک زیرماژول
func (uc *CatalogUseCase) SetFeaturePrice(ctx context.Context, featureID uuid.UUID, priceIRR int64, discountPercent float64) error {
	if priceIRR < 0 {
		return apperror.New("INVALID_PRICE", "قیمت نمی‌تواند منفی باشد", 400)
	}
	if discountPercent < 0 || discountPercent > 100 {
		return apperror.New("INVALID_DISCOUNT", "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد", 400)
	}
	return uc.catalog.SetFeaturePrice(ctx, featureID, priceIRR, discountPercent)
}

// SetModulePrice — تعیین قیمت و تخفیف یک ماژول (مدل سپیدار)
func (uc *CatalogUseCase) SetModulePrice(ctx context.Context, moduleCode string, priceIRR int64, discountPercent float64) error {
	if priceIRR < 0 {
		return apperror.New("INVALID_PRICE", "قیمت نمی‌تواند منفی باشد", 400)
	}
	if discountPercent < 0 || discountPercent > 100 {
		return apperror.New("INVALID_DISCOUNT", "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد", 400)
	}
	return uc.catalog.SetModulePrice(ctx, strings.TrimSpace(moduleCode), priceIRR, discountPercent)
}

// PublicCatalogResult — کاتالوگ عمومی: ماژول‌های قابل‌فروشِ فعال + پلن‌های فعال
type PublicCatalogResult struct {
	Modules []*PublicModule    `json:"modules"`
	Plans   []*domain.PlanItem `json:"plans"`
	// Pricing — قیمت ماژولی برای ماشین‌حساب لندینگ. کاربر تیک می‌زند و
	// قیمت را می‌بیند، بدون نیاز به ثبت‌نام.
	Pricing []*PublicModulePrice `json:"pricing"`
	Periods []*PublicPeriod      `json:"periods"`
}

type PublicModulePrice struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	MonthlyPrice     string   `json:"monthly_price"`
	LifetimePrice    *string  `json:"lifetime_price"`
	AnnualSupportFee *string  `json:"annual_support_fee"`
	IsCore           bool     `json:"is_core"`
	Requires         []string `json:"requires"`
}

type PublicPeriod struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Months          int    `json:"months"`
	DiscountPercent string `json:"discount_percent"`
}

// PublicModule — ماژول به‌همراه زیرماژول‌هایش برای نمایش عمومی در لندینگ
type PublicModule struct {
	*domain.Module
	Features []*domain.ModuleFeature `json:"features"`
}

// SetBilling — تزریق قیمت‌گذاری برای کاتالوگ عمومی
func (uc *CatalogUseCase) SetBilling(b *BillingUseCase) { uc.billing = b }

// OnEntitlementsChange — هنگام تغییر دسترسی ماژول/زیرمجموعه (سراسری: nil، یک شرکت: شناسه‌اش) فراخوانده می‌شود
// تا کش دسترسی‌های اعمال‌شده در Backend فوراً تازه شود.
func (uc *CatalogUseCase) OnEntitlementsChange(fn func(tenantID *uuid.UUID)) { uc.onChange = fn }

func (uc *CatalogUseCase) changed(tenantID *uuid.UUID) {
	if uc.onChange != nil {
		uc.onChange(tenantID)
	}
}
