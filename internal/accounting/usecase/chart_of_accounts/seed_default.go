package chart_of_accounts

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)



// SeedDefaultUseCase ایجاد سرفصل‌های پیش‌فرض و dimension types برای شرکت جدید
type SeedDefaultUseCase struct {
	accounts       domain.AccountRepository
	dimensionTypes domain.DimensionTypeRepository
}

func NewSeedDefaultUseCase(
	accounts domain.AccountRepository,
	dimensionTypes domain.DimensionTypeRepository,
) *SeedDefaultUseCase {
	return &SeedDefaultUseCase{accounts: accounts, dimensionTypes: dimensionTypes}
}

// InitDimensionTypesOnly فقط dimension types پیش‌فرض را می‌سازد.
// این هنگام ساخت tenant به‌صورت خودکار صدا زده می‌شود.
// سرفصل‌ها در این مرحله seed نمی‌شوند — کاربر باید با دکمه «بارگذاری سرفصل‌های پیش‌فرض» این کار را انجام دهد.
func (uc *SeedDefaultUseCase) InitDimensionTypesOnly(ctx context.Context, tenantID uuid.UUID) error {
	if err := uc.dimensionTypes.BulkCreateSystem(ctx, tenantID); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("seed dimension types: %w", err))
	}
	return nil
}

// Execute — کدینگ چهارسطحی پیش‌فرض (گروه، کل، معین، تفصیلی).
//
// داده‌ها در تابع SQL seed_default_chart_of_accounts هستند که تریگر ثبت
// شرکت هم صدایش می‌زند؛ این مسیر برای دکمه‌ی «بارگذاری سرفصل‌های
// پیش‌فرض» و onboarding است. اگر شرکت سرفصل داشته باشد بی‌اثر است.
func (uc *SeedDefaultUseCase) Execute(ctx context.Context, tenantID uuid.UUID) error {
	if err := uc.dimensionTypes.BulkCreateSystem(ctx, tenantID); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("seed dimension types: %w", err))
	}
	if _, err := uc.accounts.SeedDefaultChart(ctx, tenantID); err != nil {
		return err
	}
	return nil
}
