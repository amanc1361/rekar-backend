package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// NextCodeUseCase — تولید کد پیشنهادی بعدی
type NextCodeUseCase struct {
	accounts domain.AccountRepository
}

func NewNextCodeUseCase(a domain.AccountRepository) *NextCodeUseCase {
	return &NextCodeUseCase{accounts: a}
}

func (uc *NextCodeUseCase) Execute(
	ctx context.Context, tenantID uuid.UUID, parentID *uuid.UUID,
) (string, error) {
	return uc.accounts.NextChildCode(ctx, tenantID, parentID)
}
