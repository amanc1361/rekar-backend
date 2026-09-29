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
	in.KeeperName, in.Phone = strings.TrimSpace(in.KeeperName), strings.TrimSpace(in.Phone)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام انبار الزامی است", 400)
	}
	// کد خودکار، قابل تغییر: اگر کاربر کدی نداد، بزرگ‌ترین کد عددی + ۱
	if in.Code == "" {
		code, err := uc.warehouses.NextCode(ctx, in.TenantID)
		if err != nil {
			return nil, err
		}
		in.Code = code
	}

	// اگر اولین انبار است، به‌صورت پیش‌فرض default شود
	existing, _ := uc.warehouses.List(ctx, in.TenantID)
	if len(existing) == 0 {
		in.IsDefault = true
	}

	return uc.warehouses.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateWarehouseInput) (*domain.Warehouse, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	in.KeeperName, in.Phone = strings.TrimSpace(in.KeeperName), strings.TrimSpace(in.Phone)
	if in.Name == "" || in.Code == "" {
		return nil, apperror.New("INVALID_INPUT", "کد و نام انبار الزامی‌اند", 400)
	}
	return uc.warehouses.Update(ctx, tenantID, id, in)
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

// NextCode — کد پیشنهادی برای فرم انبار تازه
func (uc *CRUDUseCase) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	return uc.warehouses.NextCode(ctx, tenantID)
}
