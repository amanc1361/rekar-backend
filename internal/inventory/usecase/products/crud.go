package products

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	products domain.ProductRepository
}

func NewCRUDUseCase(products domain.ProductRepository) *CRUDUseCase {
	return &CRUDUseCase{products: products}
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
	return uc.products.GetByID(ctx, tenantID, id)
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
	return uc.products.GetByID(ctx, tenantID, id)
}

// UpdateImageURL — به‌روزرسانی فقط فیلد image_url (Phase 4.2)
// خالی‌گذاشتن imageURL یعنی حذف عکس
func (uc *CRUDUseCase) UpdateImageURL(
	ctx context.Context, tenantID, id uuid.UUID, imageURL string,
) error {
	return uc.products.UpdateImageURL(ctx, tenantID, id, imageURL)
}
