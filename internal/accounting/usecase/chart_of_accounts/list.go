package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ListUseCase
type ListUseCase struct {
	accounts domain.AccountRepository
}

func NewListUseCase(accounts domain.AccountRepository) *ListUseCase {
	return &ListUseCase{accounts: accounts}
}

func (uc *ListUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	filter domain.AccountFilter,
) ([]*domain.LedgerAccount, error) {
	return uc.accounts.List(ctx, tenantID, filter)
}
