package products

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

var decimalZero = decimal.Zero

type CRUDUseCase struct {
	products domain.ProductRepository
	units    domain.ProductUnitRepository
}

func NewCRUDUseCase(products domain.ProductRepository) *CRUDUseCase {
	return &CRUDUseCase{products: products}
}

// SetUnitRepo — تزریق repository واحدهای فرعی (اختیاری، در container).
func (uc *CRUDUseCase) SetUnitRepo(units domain.ProductUnitRepository) {
	uc.units = units
}

// loadUnits — واحدهای فرعی را روی محصول پر می‌کند (اگر repo تزریق شده باشد).
func (uc *CRUDUseCase) loadUnits(ctx context.Context, p *domain.Product) {
	if uc.units == nil || p == nil {
		return
	}
	units, err := uc.units.ListByProduct(ctx, p.TenantID, p.ID)
	if err == nil {
		p.Units = units
	}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateProductInput) (*domain.Product, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "کد و نام الزامی هستند", 400)
	}
	if in.BaseUnit == "" {
		in.BaseUnit = "عدد"
	}
	if in.ProductType == "" {
		in.ProductType = domain.ProductTypeGoods
	}
	if in.ValuationMethod == "" {
		in.ValuationMethod = domain.ValuationWeightedAvg
	}
	// خدمات track stock نمی‌شوند
	if in.ProductType == domain.ProductTypeService {
		in.TrackStock = false
		in.TrackingMode = domain.TrackingNone
	}
	return uc.products.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateProductInput) (*domain.Product, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}
	return uc.products.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasMovements, err := uc.products.HasMovements(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasMovements {
		return apperror.New("HAS_MOVEMENTS",
			"این محصول دارای گردش انبار است — به‌جای حذف، غیرفعالش کنید", 400)
	}
	return uc.products.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error) {
	p, err := uc.products.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	uc.loadUnits(ctx, p)
	return p, nil
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListProductOptions) ([]*domain.Product, int64, error) {
	return uc.products.List(ctx, tenantID, opts)
}

func (uc *CRUDUseCase) Search(ctx context.Context, tenantID uuid.UUID, query string) ([]*domain.Product, error) {
	if strings.TrimSpace(query) == "" {
		return []*domain.Product{}, nil
	}
	return uc.products.Search(ctx, tenantID, query, 20)
}

// GetByID — alias for handler convenience
func (uc *CRUDUseCase) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error) {
	p, err := uc.products.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	uc.loadUnits(ctx, p)
	return p, nil
}

// ListUnits — واحدهای فرعی یک کالا
func (uc *CRUDUseCase) ListUnits(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductUnit, error) {
	if uc.units == nil {
		return []*domain.ProductUnit{}, nil
	}
	return uc.units.ListByProduct(ctx, tenantID, productID)
}

// ReplaceUnits — جایگزینی کامل واحدهای فرعی یک کالا
func (uc *CRUDUseCase) ReplaceUnits(ctx context.Context, tenantID, productID uuid.UUID, units []domain.ProductUnitInput) error {
	if uc.units == nil {
		return apperror.New("NOT_SUPPORTED", "مدیریت واحد فرعی در دسترس نیست", 500)
	}
	// اعتبارسنجی: نام‌ها یکتا و ضریب مثبت
	seen := map[string]bool{}
	for i := range units {
		units[i].UnitName = strings.TrimSpace(units[i].UnitName)
		if units[i].UnitName == "" {
			continue
		}
		if units[i].ConversionToBase.LessThanOrEqual(decimalZero) {
			return apperror.New("INVALID_INPUT", "ضریب تبدیل باید بزرگ‌تر از صفر باشد", 400)
		}
		if seen[units[i].UnitName] {
			return apperror.New("INVALID_INPUT", "نام واحد تکراری است: "+units[i].UnitName, 400)
		}
		seen[units[i].UnitName] = true
	}
	return uc.units.ReplaceForProduct(ctx, tenantID, productID, units)
}

// UpdateImageURL — به‌روزرسانی فقط فیلد image_url (Phase 4.2)
// خالی‌گذاشتن imageURL یعنی حذف عکس
func (uc *CRUDUseCase) UpdateImageURL(
	ctx context.Context, tenantID, id uuid.UUID, imageURL string,
) error {
	return uc.products.UpdateImageURL(ctx, tenantID, id, imageURL)
}
