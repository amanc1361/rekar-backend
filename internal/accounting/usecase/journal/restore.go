// Package journal — Restore Soft-Deleted Entry
//
// بازیابی یک سند نرم‌حذف‌شده. سال مالی نباید بسته باشد.

package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type RestoreUseCase struct {
	journals    domain.JournalRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewRestoreUseCase(
	j domain.JournalRepository,
	f domain.FiscalYearRepository,
	a domain.AuditLogRepository,
) *RestoreUseCase {
	return &RestoreUseCase{journals: j, fiscalYears: f, audit: a}
}

func (uc *RestoreUseCase) Execute(
	ctx context.Context,
	tenantID, entryID, userID uuid.UUID,
) error {
	// 1) دریافت سند
	entry, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}
	if entry.DeletedAt == nil {
		return apperror.New("NOT_DELETED", "سند حذف شده نیست", 400)
	}

	if entry.MergedIntoEntryID != nil || entry.AggregationReversedAt != nil {
		return apperror.New("UNDO_AGGREGATION_REQUIRED", "اسناد ادغام‌شده فقط با بازگردانی ادغام بازیابی می‌شوند", 409)
	}
	// 2) سال مالی نباید بسته باشد
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, entry.FiscalYearID)
	if err != nil {
		return err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return apperror.New("FY_CLOSED",
			"بازیابی سند در سال مالی بسته/بایگانی مجاز نیست. ابتدا سال مالی را بازکنید.", 400)
	}

	// 3) restore
	if err := uc.journals.Restore(ctx, tenantID, entryID, userID); err != nil {
		return err
	}

	// 4) audit
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "restore",
		UserID:     userID,
		Note:       "سند بازیابی شد",
	})

	return nil
}
