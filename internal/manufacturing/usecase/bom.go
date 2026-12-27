package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type BOMUseCase struct {
	repo domain.BOMRepository
}

func NewBOMUseCase(repo domain.BOMRepository) *BOMUseCase {
	return &BOMUseCase{repo: repo}
}

func (uc *BOMUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateBOMInput) (*domain.BillOfMaterials, error) {
	if in.Purpose == "" {
		in.Purpose = "production"
	}
	if in.Purpose != "production" && in.Purpose != "rework" {
		return nil, apperror.New("INVALID_BOM_PURPOSE", "کاربرد فرمول معتبر نیست", 400)
	}
	if in.Purpose == "rework" {
		in.IsDefault = false
	}
	if in.ProductID == uuid.Nil {
		return nil, apperror.New("INVALID_PRODUCT", "محصول الزامی است", 400)
	}
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperror.New("INVALID_CODE", "کد BOM الزامی است", 400)
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام BOM الزامی است", 400)
	}
	if in.OutputQuantity.IsZero() || in.OutputQuantity.IsNegative() {
		return nil, apperror.New("INVALID_OUTPUT", "مقدار خروجی باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.MinutesPerUnit.IsNegative() {
		return nil, apperror.New("INVALID_TIME", "زمان تولید هر واحد نمی‌تواند منفی باشد", 400)
	}
	if strings.TrimSpace(in.OutputUnit) == "" {
		return nil, apperror.New("INVALID_UNIT", "واحد خروجی الزامی است", 400)
	}
	if len(in.Items) == 0 && in.Purpose != "rework" {
		return nil, apperror.New("NO_ITEMS", "حداقل یک ماده اولیه باید تعریف شود", 400)
	}

	// چک یکتا بودن code
	existing, err := uc.repo.GetByCode(ctx, tenantID, in.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("BOM_CODE_TAKEN", "این کد BOM قبلاً وجود دارد", 409)
	}

	if strings.TrimSpace(in.Version) == "" {
		in.Version = "1.0"
	}

	bom := &domain.BillOfMaterials{
		MinutesPerUnit:  in.MinutesPerUnit,
		OutputVariantID: in.OutputVariantID, Purpose: in.Purpose,
		TenantID:       tenantID,
		ProductID:      in.ProductID,
		Code:           strings.TrimSpace(in.Code),
		Name:           strings.TrimSpace(in.Name),
		Description:    in.Description,
		Version:        in.Version,
		OutputQuantity: in.OutputQuantity,
		OutputUnit:     in.OutputUnit,
		IsDefault:      in.IsDefault,
		IsActive:       in.IsActive,
		Notes:          in.Notes,
	}

	items := make([]*domain.BOMItem, 0, len(in.Items))
	for i, it := range in.Items {
		if it.ComponentProductID == uuid.Nil {
			return nil, apperror.New("INVALID_COMPONENT", "ماده اولیه نامعتبر", 400)
		}
		if it.ComponentProductID == in.ProductID {
			return nil, apperror.New("SELF_REFERENCE", "محصول نمی‌تواند ماده اولیه‌ی خودش باشد", 400)
		}
		if it.Quantity.IsZero() || it.Quantity.IsNegative() {
			return nil, apperror.New("INVALID_QTY", "مقدار ماده اولیه باید بزرگ‌تر از صفر باشد", 400)
		}
		if it.WastagePercent.IsNegative() || it.WastagePercent.GreaterThan(decimal.NewFromInt(100)) {
			return nil, apperror.New("INVALID_WASTAGE", "درصد ضایعات باید بین ۰ تا ۱۰۰ باشد", 400)
		}
		so := it.SortOrder
		if so == 0 {
			so = i + 1
		}
		items = append(items, &domain.BOMItem{
			ComponentVariantID: it.ComponentVariantID,
			ComponentProductID: it.ComponentProductID,
			Quantity:           it.Quantity,
			Unit:               it.Unit,
			UnitID:             it.UnitID,
			WastagePercent:     it.WastagePercent,
			SortOrder:          so,
			Notes:              it.Notes,
		})
	}

	if err := uc.repo.Create(ctx, bom, items); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, bom.ID)
}

func (uc *BOMUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateBOMInput) (*domain.BillOfMaterials, error) {
	bom, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if in.Purpose == "" {
		in.Purpose = bom.Purpose
	}
	if in.Purpose != bom.Purpose {
		return nil, apperror.New("BOM_PURPOSE_IMMUTABLE", "کاربرد فرمول ثابت است؛ فرمول دیگری ایجاد کنید", 400)
	}
	if in.Purpose == "rework" {
		in.IsDefault = false
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام BOM الزامی است", 400)
	}
	if in.OutputQuantity.IsZero() || in.OutputQuantity.IsNegative() {
		return nil, apperror.New("INVALID_OUTPUT", "مقدار خروجی باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.MinutesPerUnit.IsNegative() {
		return nil, apperror.New("INVALID_TIME", "زمان تولید هر واحد نمی‌تواند منفی باشد", 400)
	}
	if len(in.Items) == 0 && in.Purpose != "rework" {
		return nil, apperror.New("NO_ITEMS", "حداقل یک ماده اولیه باید تعریف شود", 400)
	}

	if strings.TrimSpace(in.OutputUnit) == "" {
		return nil, apperror.New("INVALID_UNIT", "واحد خروجی الزامی است", 400)
	}
	bom.OutputVariantID = in.OutputVariantID
	bom.Name = strings.TrimSpace(in.Name)
	bom.Description = in.Description
	if strings.TrimSpace(in.Version) != "" {
		bom.Version = in.Version
	}
	bom.OutputQuantity = in.OutputQuantity
	bom.MinutesPerUnit = in.MinutesPerUnit
	bom.OutputUnit = in.OutputUnit
	bom.IsDefault = in.IsDefault
	bom.IsActive = in.IsActive
	bom.Notes = in.Notes

	items := make([]*domain.BOMItem, 0, len(in.Items))
	for i, it := range in.Items {
		if it.ComponentProductID == uuid.Nil {
			return nil, apperror.New("INVALID_COMPONENT", "ماده اولیه نامعتبر", 400)
		}
		if it.ComponentProductID == bom.ProductID {
			return nil, apperror.New("SELF_REFERENCE", "محصول نمی‌تواند ماده اولیه‌ی خودش باشد", 400)
		}
		if it.Quantity.IsZero() || it.Quantity.IsNegative() {
			return nil, apperror.New("INVALID_QTY", "مقدار ماده اولیه باید بزرگ‌تر از صفر باشد", 400)
		}
		if it.WastagePercent.IsNegative() || it.WastagePercent.GreaterThan(decimal.NewFromInt(100)) {
			return nil, apperror.New("INVALID_WASTAGE", "درصد ضایعات باید بین ۰ تا ۱۰۰ باشد", 400)
		}
		so := it.SortOrder
		if so == 0 {
			so = i + 1
		}
		items = append(items, &domain.BOMItem{
			ComponentVariantID: it.ComponentVariantID,
			ComponentProductID: it.ComponentProductID,
			Quantity:           it.Quantity,
			Unit:               it.Unit,
			UnitID:             it.UnitID,
			WastagePercent:     it.WastagePercent,
			SortOrder:          so,
			Notes:              it.Notes,
		})
	}

	if err := uc.repo.Update(ctx, bom, items); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, bom.ID)
}

func (uc *BOMUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *BOMUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.BillOfMaterials, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *BOMUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.BOMListFilter) ([]*domain.BillOfMaterials, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

func (uc *BOMUseCase) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.BillOfMaterials, error) {
	return uc.repo.ListByProduct(ctx, tenantID, productID)
}
