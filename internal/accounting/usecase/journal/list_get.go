package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ListUseCase
type ListUseCase struct {
	journals domain.JournalRepository
}

func NewListUseCase(journals domain.JournalRepository) *ListUseCase {
	return &ListUseCase{journals: journals}
}

func (uc *ListUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	filter domain.JournalFilter,
	page, perPage int,
) ([]*domain.JournalEntry, int64, error) {
	if perPage <= 0 || perPage > 100 {
		perPage = 25
	}
	if page < 1 {
		page = 1
	}
	return uc.journals.List(ctx, tenantID, filter, page, perPage)
}

// GetUseCase
type GetUseCase struct {
	journals domain.JournalRepository
}

func NewGetUseCase(journals domain.JournalRepository) *GetUseCase {
	return &GetUseCase{journals: journals}
}

func (uc *GetUseCase) Execute(
	ctx context.Context,
	tenantID, id uuid.UUID,
) (*domain.JournalEntry, error) {
	return uc.journals.GetByID(ctx, tenantID, id)
}
