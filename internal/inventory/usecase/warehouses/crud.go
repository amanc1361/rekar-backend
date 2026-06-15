package warehouses

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	warehouses domain.WarehouseRepository
}

func NewCRUDUseCase(warehouses domain.WarehouseRepository) *CRUDUseCase {
	return &CRUDUseCase{warehouses: warehouses}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateWarehouseInput) (*domain.Warehouse, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "کد و نام الزامی هستند", 400)
	}

	// اگر اولین انبار است، به‌صورت پیش‌فرض default شود
	existing, _ := uc.warehouses.List(ctx, in.TenantID)
	if len(existing) == 0 {
		in.IsDefault = true
	}

	return uc.warehouses.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, name, desc, addr string, isActive bool) (*domain.Warehouse, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}
	return uc.warehouses.Update(ctx, tenantID, id, name, desc, addr, isActive)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasMovements, err := uc.warehouses.HasMovements(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasMovements {
		return apperror.New("HAS_MOVEMENTS",
			"این انبار دارای گردش است — به‌جای حذف، غیرفعالش کنید", 400)
	}
	return uc.warehouses.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) SetDefault(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.warehouses.SetDefault(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Warehouse, error) {
	return uc.warehouses.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.Warehouse, error) {
	return uc.warehouses.List(ctx, tenantID)
}
