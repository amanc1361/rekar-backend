package settings

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// UseCase — مدیریت تنظیمات ماژول انبار (مثل حساب‌های پیش‌فرض)
type UseCase struct {
	settings domain.SettingsRepository
}

func NewUseCase(s domain.SettingsRepository) *UseCase {
	return &UseCase{settings: s}
}

func (uc *UseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.InventorySettings, error) {
	return uc.settings.Get(ctx, tenantID)
}

func (uc *UseCase) Update(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateInventorySettingsInput) (*domain.InventorySettings, error) {
	return uc.settings.Upsert(ctx, tenantID, in)
}
