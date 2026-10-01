package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// DeleteDraftUseCase حذف سند draft
// نکته: فقط draft قابل حذف است. temp و final باید void شوند.
// این برای حالتی است که کاربر اشتباهی سندی را شروع کرده و می‌خواهد لغوش کند.
// شماره سند gap-free باقی می‌ماند چون از sequence استفاده شده — این یک trade-off است.
// در عمل: بعد از delete، شماره سند بعدی همان MAX+1 خواهد بود ولی gap حفظ می‌شود
// (راه دیگر: مارک کردن به عنوان voided که بهتر است)
type DeleteDraftUseCase struct {
	journals domain.JournalRepository
	audit    domain.AuditLogRepository
}

func NewDeleteDraftUseCase(
	journals domain.JournalRepository,
	audit domain.AuditLogRepository,
) *DeleteDraftUseCase {
	return &DeleteDraftUseCase{journals: journals, audit: audit}
}

func (uc *DeleteDraftUseCase) Execute(
	ctx context.Context,
	tenantID, entryID uuid.UUID,
	userID uuid.UUID,
) error {
	existing, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}

	if err := ensureEngineVoucherConfirmed(ctx, existing, "حذف"); err != nil {
		return err
	}
	if existing.Status != domain.StatusDraft {
		return apperror.New("ENTRY_NOT_DRAFT",
			"فقط اسناد پیش‌نویس قابل حذف هستند — برای بقیه از ابطال استفاده کنید", 400)
	}

	if err := uc.journals.Delete(ctx, tenantID, entryID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "delete",
		UserID:     userID,
		Before: map[string]any{
			"document_number": existing.DocumentNumber,
		},
	})

	return nil
}
