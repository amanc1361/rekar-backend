package reports

import (
	"context"

	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// JournalLedgerUseCase دفتر روزنامه (همه اسناد)
type JournalLedgerUseCase struct {
	reports domain.ReportRepository
}

func NewJournalLedgerUseCase(reports domain.ReportRepository) *JournalLedgerUseCase {
	return &JournalLedgerUseCase{reports: reports}
}

func (uc *JournalLedgerUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
) ([]*domain.JournalLedgerRow, error) {
	return uc.reports.JournalLedgerEntries(ctx, filter)
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// Stream پیمایش استریمی دفتر روزنامه؛ برای هر سند yield صدا زده می‌شود.
func (uc *JournalLedgerUseCase) Stream(
	ctx context.Context,
	filter domain.ReportFilter,
	yield func(*domain.JournalLedgerRow) error,
) error {
	return uc.reports.JournalLedgerStream(ctx, filter, yield)
}
