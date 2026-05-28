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
	plans   subdomain.PlanRepository
	catalog domain.CatalogRepository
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
	MaxUsers        int
	DisplayOrder    int
}

// buildLimits — ساخت JSON limits از ماژول‌ها و max_users
func buildLimits(modules []string, maxUsers int) ([]byte, error) {
	if modules == nil {
		modules = []string{}
	}
	limits := map[string]any{
		"modules":   modules,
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

	limits, err := buildLimits(in.Modules, in.MaxUsers)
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

	limits, err := buildLimits(in.Modules, in.MaxUsers)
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
