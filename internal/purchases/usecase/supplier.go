package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ── Supplier Use Cases ───────────────────────────────────────────

type SupplierCRUDUseCase struct {
	repo     domain.SupplierRepository
	settings domain.PurchasesSettingsRepository
}

func NewSupplierCRUD(r domain.SupplierRepository, s domain.PurchasesSettingsRepository) *SupplierCRUDUseCase {
	return &SupplierCRUDUseCase{repo: r, settings: s}
}

func (uc *SupplierCRUDUseCase) Create(ctx context.Context, in *domain.CreateSupplierInput) (*domain.Supplier, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_SUPPLIER", "name is required", 400)
	}
	if in.Code == "" {
		code, _ := uc.repo.NextCode(ctx, in.TenantID)
		in.Code = code
	}
	if in.SupplierType == "" {
		in.SupplierType = domain.SupplierTypePerson
	}
	return uc.repo.Create(ctx, in)
}

func (uc *SupplierCRUDUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.Supplier, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *SupplierCRUDUseCase) List(ctx context.Context, f *domain.ListSuppliersFilter) ([]*domain.Supplier, int64, error) {
	return uc.repo.List(ctx, f)
}

func (uc *SupplierCRUDUseCase) Search(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*domain.Supplier, error) {
	return uc.repo.Search(ctx, tenantID, q, limit)
}

func (uc *SupplierCRUDUseCase) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateSupplierInput) (*domain.Supplier, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_SUPPLIER", "name is required", 400)
	}
	return uc.repo.Update(ctx, id, tenantID, in)
}

func (uc *SupplierCRUDUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}

func (uc *SupplierCRUDUseCase) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	return uc.repo.GetBalance(ctx, id, tenantID)
}
