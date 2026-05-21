package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// GetUseCase خواندن یک سرفصل با ID
type GetUseCase struct {
	accounts domain.AccountRepository
}

func NewGetUseCase(accounts domain.AccountRepository) *GetUseCase {
	return &GetUseCase{accounts: accounts}
}

func (uc *GetUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID) (*domain.LedgerAccount, error) {
	return uc.accounts.GetByID(ctx, tenantID, id)
}
