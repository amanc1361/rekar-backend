package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
)

// promoterAdapter — تطبیق‌دهنده‌ی PromoteToTempUseCase + PostFinalUseCase
// به اینترفیس JournalPromoter که ImportVouchers نیاز دارد.
type promoterAdapter struct {
	promote  *journal.PromoteToTempUseCase
	final    *journal.PostFinalUseCase
}

// NewJournalPromoter — یک JournalPromoter از دو usecase می‌سازد.
func NewJournalPromoter(promote *journal.PromoteToTempUseCase, final *journal.PostFinalUseCase) JournalPromoter {
	return &promoterAdapter{promote: promote, final: final}
}

func (a *promoterAdapter) PromoteToTemp(ctx context.Context, tenantID, entryID, userID uuid.UUID) error {
	return a.promote.Execute(ctx, tenantID, entryID, userID)
}

func (a *promoterAdapter) PostFinal(ctx context.Context, tenantID, entryID, userID uuid.UUID) error {
	return a.final.Execute(ctx, tenantID, entryID, userID)
}
