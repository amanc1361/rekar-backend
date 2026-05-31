// Package journal — List Deleted Entries
//
// لیست سندهای نرم‌حذف‌شده (برای مشاهده و احتمالاً بازیابی).

package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

type ListDeletedUseCase struct {
	journals domain.JournalRepository
}

func NewListDeletedUseCase(j domain.JournalRepository) *ListDeletedUseCase {
	return &ListDeletedUseCase{journals: j}
}

type ListDeletedInput struct {
	TenantID     uuid.UUID
	FiscalYearID *uuid.UUID
	Page         int
	PerPage      int
}

func (uc *ListDeletedUseCase) Execute(
	ctx context.Context, in ListDeletedInput,
) ([]*domain.JournalEntry, int64, error) {
	if in.Page < 1 {
		in.Page = 1
	}
	if in.PerPage < 1 || in.PerPage > 200 {
		in.PerPage = 20
	}
	return uc.journals.ListDeleted(ctx, in.TenantID, in.FiscalYearID, in.Page, in.PerPage)
}
