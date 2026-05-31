package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type AssetUseCase struct {
	repo       domain.AssetRepository
	categories domain.CategoryRepository
}

func NewAssetUseCase(repo domain.AssetRepository, categories domain.CategoryRepository) *AssetUseCase {
	return &AssetUseCase{repo: repo, categories: categories}
}

func (uc *AssetUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateAssetInput) (*domain.Asset, error) {
	if in.CategoryID == uuid.Nil {
		return nil, apperror.New("INVALID_CATEGORY", "انتخاب گروه دارایی الزامی است", 400)
	}
	cat, err := uc.categories.GetByID(ctx, tenantID, in.CategoryID)
	if err != nil {
		return nil, err
	}
	if !cat.IsActive {
		return nil, apperror.New("CATEGORY_INACTIVE", "گروه دارایی غیرفعال است", 400)
	}

	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_NAME", "نام دارایی الزامی است", 400)
	}
	if in.AcquisitionCost.IsZero() || in.AcquisitionCost.IsNegative() {
		return nil, apperror.New("INVALID_COST", "بهای تمام‌شده باید مثبت باشد", 400)
	}
	if in.SalvageValue.IsNegative() {
		return nil, apperror.New("INVALID_SALVAGE", "ارزش اسقاط نمی‌تواند منفی باشد", 400)
	}
	if in.SalvageValue.GreaterThanOrEqual(in.AcquisitionCost) {
		return nil, apperror.New("SALVAGE_TOO_HIGH",
			"ارزش اسقاط نمی‌تواند بیش از بهای تمام‌شده باشد", 400)
	}
	if in.PurchaseDate.IsZero() {
		return nil, apperror.New("INVALID_DATE", "تاریخ خرید الزامی است", 400)
	}
	if in.InServiceDate.IsZero() {
		in.InServiceDate = in.PurchaseDate
	}
	if in.InServiceDate.Before(in.PurchaseDate) {
		return nil, apperror.New("INVALID_IN_SERVICE",
			"تاریخ بهره‌برداری نمی‌تواند قبل از تاریخ خرید باشد", 400)
	}

	// روش استهلاک پیش‌فرض از category
	if in.DepreciationMethod == "" {
		in.DepreciationMethod = cat.DefaultDepMethod
	}
	if in.UsefulLifeMonths <= 0 {
		in.UsefulLifeMonths = cat.DefaultUsefulLifeYears * 12
	}
	if in.UsefulLifeMonths > 1200 {
		return nil, apperror.New("INVALID_LIFE", "عمر مفید بیش از حد بزرگ است", 400)
	}

	// اعتبارسنجی method-specific
	if in.DepreciationMethod == domain.MethodDeclining {
		if in.DecliningRate.IsZero() || in.DecliningRate.IsNegative() {
			return nil, apperror.New("INVALID_RATE",
				"برای روش نزولی، نرخ استهلاک سالانه باید مثبت باشد", 400)
		}
		if in.DecliningRate.GreaterThan(decimal.NewFromInt(1)) {
			return nil, apperror.New("INVALID_RATE",
				"نرخ سالانه باید کسری باشد (مثل ۰.۲ برای ۲۰٪)", 400)
		}
	}
	if in.DepreciationMethod == domain.MethodUnitsOfProduction {
		if in.TotalUnits.IsZero() || in.TotalUnits.IsNegative() {
			return nil, apperror.New("INVALID_UNITS",
				"برای روش واحد تولید، کل واحدهای قابل تولید باید مثبت باشد", 400)
		}
	}

	// شماره دارایی
	assetNo := strings.TrimSpace(in.AssetNo)
	if assetNo == "" {
		assetNo, err = uc.repo.NextAssetNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	} else {
		existing, err := uc.repo.GetByAssetNo(ctx, tenantID, assetNo)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, apperror.New("ASSET_NO_TAKEN", "این شماره دارایی قبلاً ثبت شده است", 409)
		}
	}

	a := &domain.Asset{
		TenantID:                tenantID,
		CategoryID:              in.CategoryID,
		AssetNo:                 assetNo,
		Name:                    in.Name,
		Description:             in.Description,
		SerialNo:                in.SerialNo,
		PurchaseDate:            in.PurchaseDate,
		InServiceDate:           in.InServiceDate,
		AcquisitionCost:         in.AcquisitionCost,
		SalvageValue:            in.SalvageValue,
		DepreciationMethod:      in.DepreciationMethod,
		UsefulLifeMonths:        in.UsefulLifeMonths,
		DecliningRate:           in.DecliningRate,
		TotalUnits:              in.TotalUnits,
		UnitsProducedToDate:     decimal.Zero,
		Status:                  domain.AssetActive,
		Location:                in.Location,
		CustodianEmployeeID:     in.CustodianEmployeeID,
		AccumulatedDepreciation: decimal.Zero,
	}
	if err := uc.repo.Create(ctx, a); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, a.ID)
}

func (uc *AssetUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateAssetInput) (*domain.Asset, error) {
	a, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if a.Status == domain.AssetDisposed {
		return nil, apperror.New("ASSET_DISPOSED",
			"دارایی واگذار شده قابل ویرایش نیست", 409)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_NAME", "نام دارایی الزامی است", 400)
	}
	a.Name = in.Name
	a.Description = in.Description
	a.SerialNo = in.SerialNo
	a.Location = in.Location
	a.CustodianEmployeeID = in.CustodianEmployeeID
	if err := uc.repo.Update(ctx, a); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *AssetUseCase) ChangeStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.AssetStatus) error {
	a, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if a.Status == domain.AssetDisposed || a.Status == domain.AssetWrittenOff {
		return apperror.New("ASSET_DISPOSED",
			"دارایی واگذارشده/معدوم‌شده قابل تغییر وضعیت نیست", 409)
	}
	// فقط بین active / under_repair / idle قابل جابه‌جایی
	if status != domain.AssetActive && status != domain.AssetUnderRepair && status != domain.AssetIdle {
		return apperror.New("INVALID_STATUS", "وضعیت نامعتبر — برای واگذاری از مسیر مخصوص استفاده کنید", 400)
	}
	return uc.repo.UpdateStatus(ctx, tenantID, id, status)
}

func (uc *AssetUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *AssetUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Asset, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *AssetUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.AssetListFilter) ([]*domain.Asset, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}
