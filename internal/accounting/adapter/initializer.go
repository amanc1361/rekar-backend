// Package adapter — پیاده‌سازی interface های تعریف‌شده در سایر ماژول‌ها
package adapter

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
)

// AccountingInitializer — پیاده‌سازی tenant.domain.AccountingInitializer
type AccountingInitializer struct {
	seed *chart_of_accounts.SeedDefaultUseCase
}

func NewAccountingInitializer(seed *chart_of_accounts.SeedDefaultUseCase) *AccountingInitializer {
	return &AccountingInitializer{seed: seed}
}

// InitForTenant فقط dimension types پایه را می‌سازد.
// سرفصل‌ها به‌صورت خودکار seed نمی‌شوند — کاربر باید با دکمه دستی این کار را انجام دهد.
func (a *AccountingInitializer) InitForTenant(ctx context.Context, tenantID uuid.UUID) error {
	return a.seed.InitDimensionTypesOnly(ctx, tenantID)
}
