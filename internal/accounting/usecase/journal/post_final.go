package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// PostFinalUseCase تغییر temp → final
// این مهم‌ترین عمل است — بعد از این:
//
//	۱. شماره روزنامه (journal_number) به صورت atomic allocate می‌شود
//	۲. سند locked می‌شود
//	۳. account_balances به‌روز می‌شود (در trigger DB یا اینجا)
//	۴. سند برای تغییر مستقیم بسته می‌شود (فقط با reversal قابل برگشت است)
type PostFinalUseCase struct {
	journals domain.JournalRepository
	audit    domain.AuditLogRepository
}

func NewPostFinalUseCase(
	journals domain.JournalRepository,
	audit domain.AuditLogRepository,
) *PostFinalUseCase {
	return &PostFinalUseCase{journals: journals, audit: audit}
}

func (uc *PostFinalUseCase) Execute(
	ctx context.Context,
	tenantID, entryID uuid.UUID,
	userID uuid.UUID,
) error {
	entry, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}

	if entry.Status != domain.StatusTemp {
		return apperror.New("INVALID_TRANSITION",
			"can only post temp entries to final (current status: "+string(entry.Status)+")", 400)
	}
	if !entry.IsBalanced() {
		return apperror.New("ENTRY_NOT_BALANCED",
			"جمع بدهکار باید با جمع بستانکار برابر باشد", 400)
	}

	// PostFinal خودش journal_number را به صورت atomic allocate می‌کند
	if err := uc.journals.PostFinal(ctx, tenantID, entryID, userID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "post_final",
		UserID:     userID,
		Note:       "Entry posted as final and locked",
	})

	return nil
}
