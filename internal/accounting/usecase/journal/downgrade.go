package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// DowngradeToDraftUseCase برگرداندن temp → draft (برای ویرایش بیشتر)
// final → draft امکان ندارد (باید reversal بزنی)
type DowngradeToDraftUseCase struct {
	journals domain.JournalRepository
	audit    domain.AuditLogRepository
}

func NewDowngradeToDraftUseCase(
	journals domain.JournalRepository,
	audit domain.AuditLogRepository,
) *DowngradeToDraftUseCase {
	return &DowngradeToDraftUseCase{journals: journals, audit: audit}
}

func (uc *DowngradeToDraftUseCase) Execute(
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
			"فقط اسناد موقت قابل بازگشت به پیش‌نویس هستند", 400)
	}

	if err := uc.journals.DowngradeToDraft(ctx, tenantID, entryID, userID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "downgrade_draft",
		UserID:     userID,
	})

	return nil
}
