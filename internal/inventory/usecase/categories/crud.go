package categories

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	categories domain.CategoryRepository
}

func NewCRUDUseCase(categories domain.CategoryRepository) *CRUDUseCase {
	return &CRUDUseCase{categories: categories}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateCategoryInput) (*domain.ProductCategory, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "category name is required", 400)
	}
	return uc.categories.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, name, description string) (*domain.ProductCategory, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.New("INVALID_INPUT", "category name is required", 400)
	}
	return uc.categories.Update(ctx, tenantID, id, name, description)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasChildren, err := uc.categories.HasChildren(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasChildren {
		return apperror.New("HAS_CHILDREN", "category has subcategories — cannot delete", 400)
	}
	hasProducts, err := uc.categories.HasProducts(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasProducts {
		return apperror.New("HAS_PRODUCTS", "category has products — cannot delete", 400)
	}
	return uc.categories.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductCategory, error) {
	return uc.categories.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.ProductCategory, error) {
	return uc.categories.List(ctx, tenantID)
}
