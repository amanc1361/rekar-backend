package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CategoryUseCase struct {
	repo domain.CategoryRepository
}

func NewCategoryUseCase(repo domain.CategoryRepository) *CategoryUseCase {
	return &CategoryUseCase{repo: repo}
}

// DefaultCategories — ۶ دسته پیش‌فرض که با ایجاد tenant جدید seed می‌شوند
// (در آینده در seedDefault خوانده می‌شود)
func DefaultCategories() []domain.CreateCategoryInput {
	hundred := decimal.NewFromInt(100)
	return []domain.CreateCategoryInput{
		{Code: "CAT-BLDG", Name: "ساختمان",
			CostAccountCode: "1112", AccumulatedDepAccountCode: "1122", DepExpenseAccountCode: "5141",
			DefaultUsefulLifeYears: 30, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.NewFromInt(10).Div(hundred).Mul(hundred), IsActive: true},
		{Code: "CAT-MACH", Name: "ماشین‌آلات و تجهیزات تولیدی",
			CostAccountCode: "1114", AccumulatedDepAccountCode: "1124", DepExpenseAccountCode: "5142",
			DefaultUsefulLifeYears: 10, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.NewFromInt(5), IsActive: true},
		{Code: "CAT-FURN", Name: "اثاثیه و منصوبات اداری",
			CostAccountCode: "1115", AccumulatedDepAccountCode: "1125", DepExpenseAccountCode: "5143",
			DefaultUsefulLifeYears: 7, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.Zero, IsActive: true},
		{Code: "CAT-VEHI", Name: "وسایل نقلیه",
			CostAccountCode: "1116", AccumulatedDepAccountCode: "1126", DepExpenseAccountCode: "5144",
			DefaultUsefulLifeYears: 7, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.NewFromInt(20), IsActive: true},
		{Code: "CAT-TOOL", Name: "ابزار و قالب",
			CostAccountCode: "1117", AccumulatedDepAccountCode: "1127", DepExpenseAccountCode: "5145",
			DefaultUsefulLifeYears: 5, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.Zero, IsActive: true},
		{Code: "CAT-COMP", Name: "تجهیزات کامپیوتری",
			CostAccountCode: "1118", AccumulatedDepAccountCode: "1128", DepExpenseAccountCode: "5146",
			DefaultUsefulLifeYears: 4, DefaultDepMethod: domain.MethodStraightLine,
			DefaultSalvagePercent: decimal.Zero, IsActive: true},
	}
}

func (uc *CategoryUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateCategoryInput) (*domain.AssetCategory, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" {
		return nil, apperror.New("INVALID_CODE", "کد گروه الزامی است", 400)
	}
	if in.Name == "" {
		return nil, apperror.New("INVALID_NAME", "نام گروه الزامی است", 400)
	}
	if in.DefaultUsefulLifeYears < 1 || in.DefaultUsefulLifeYears > 100 {
		return nil, apperror.New("INVALID_LIFE", "عمر مفید پیش‌فرض باید بین ۱ تا ۱۰۰ سال باشد", 400)
	}
	if in.DefaultDepMethod == "" {
		in.DefaultDepMethod = domain.MethodStraightLine
	}
	if in.DefaultSalvagePercent.IsNegative() || in.DefaultSalvagePercent.GreaterThanOrEqual(decimal.NewFromInt(100)) {
		return nil, apperror.New("INVALID_SALVAGE", "درصد ارزش اسقاط نامعتبر است", 400)
	}

	existing, err := uc.repo.GetByCode(ctx, tenantID, in.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("CATEGORY_CODE_TAKEN", "این کد گروه قبلاً ثبت شده است", 409)
	}

	c := &domain.AssetCategory{
		TenantID:                  tenantID,
		Code:                      in.Code,
		Name:                      in.Name,
		CostAccountCode:           in.CostAccountCode,
		AccumulatedDepAccountCode: in.AccumulatedDepAccountCode,
		DepExpenseAccountCode:     in.DepExpenseAccountCode,
		DefaultUsefulLifeYears:    in.DefaultUsefulLifeYears,
		DefaultDepMethod:          in.DefaultDepMethod,
		DefaultSalvagePercent:     in.DefaultSalvagePercent,
		IsActive:                  in.IsActive,
		Notes:                     in.Notes,
	}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, c.ID)
}

func (uc *CategoryUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateCategoryInput) (*domain.AssetCategory, error) {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_NAME", "نام گروه الزامی است", 400)
	}
	if in.DefaultUsefulLifeYears < 1 || in.DefaultUsefulLifeYears > 100 {
		return nil, apperror.New("INVALID_LIFE", "عمر مفید پیش‌فرض نامعتبر است", 400)
	}
	c.Name = in.Name
	c.CostAccountCode = in.CostAccountCode
	c.AccumulatedDepAccountCode = in.AccumulatedDepAccountCode
	c.DepExpenseAccountCode = in.DepExpenseAccountCode
	c.DefaultUsefulLifeYears = in.DefaultUsefulLifeYears
	c.DefaultDepMethod = in.DefaultDepMethod
	c.DefaultSalvagePercent = in.DefaultSalvagePercent
	c.IsActive = in.IsActive
	c.Notes = in.Notes
	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *CategoryUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *CategoryUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.AssetCategory, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *CategoryUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.CategoryListFilter) ([]*domain.AssetCategory, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

// SeedDefaults — ایجاد گروه‌های پیش‌فرض اگر وجود نداشته باشند
func (uc *CategoryUseCase) SeedDefaults(ctx context.Context, tenantID uuid.UUID) (int, error) {
	created := 0
	for _, in := range DefaultCategories() {
		existing, err := uc.repo.GetByCode(ctx, tenantID, in.Code)
		if err != nil {
			return created, err
		}
		if existing != nil {
			continue
		}
		if _, err := uc.Create(ctx, tenantID, in); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}
