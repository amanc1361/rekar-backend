package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// PromoteToTempUseCase تغییر draft → temp
// این عمل: ۱) چک موازنه ۲) چک ردیف‌ها ۳) تغییر status
// در temp همچنان قابل ویرایش است
type PromoteToTempUseCase struct {
	journals domain.JournalRepository
	audit    domain.AuditLogRepository
}

func NewPromoteToTempUseCase(
	journals domain.JournalRepository,
	audit domain.AuditLogRepository,
) *PromoteToTempUseCase {
	return &PromoteToTempUseCase{journals: journals, audit: audit}
}

func (uc *PromoteToTempUseCase) Execute(
	ctx context.Context,
	tenantID, entryID uuid.UUID,
	userID uuid.UUID,
) error {
	entry, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}
	if entry.Status != domain.StatusDraft {
		return apperror.New("INVALID_TRANSITION",
			"فقط اسناد پیش‌نویس قابل تبدیل به موقت هستند", 400)
	}
	if !entry.IsBalanced() {
		return apperror.New("ENTRY_NOT_BALANCED",
			"جمع بدهکار باید با جمع بستانکار برابر باشد", 400)
	}
	if entry.TotalDebit.IsZero() {
		return apperror.New("ENTRY_EMPTY",
			"جمع سند صفر است — ابتدا ردیف اضافه کنید", 400)
	}

	if err := uc.journals.PromoteToTemp(ctx, tenantID, entryID, userID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "promote_temp",
		UserID:     userID,
	})

	return nil
}
