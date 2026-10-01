package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// VoidUseCase باطل کردن سند draft یا temp
// نکته: سند final با void نمی‌شود — باید reversal بزنی
type VoidUseCase struct {
	journals domain.JournalRepository
	audit    domain.AuditLogRepository
}

func NewVoidUseCase(journals domain.JournalRepository, audit domain.AuditLogRepository) *VoidUseCase {
	return &VoidUseCase{journals: journals, audit: audit}
}

func (uc *VoidUseCase) Execute(
	ctx context.Context,
	tenantID, entryID uuid.UUID,
	userID uuid.UUID,
	reason string,
) error {
	entry, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}

	if err := ensureEngineVoucherConfirmed(ctx, entry, "ابطال"); err != nil {
		return err
	}
	if entry.Status == domain.StatusFinal {
		return apperror.New("CANNOT_VOID_FINAL",
			"اسناد نهایی قابل ابطال نیستند — از سند برگشتی استفاده کنید", 400)
	}
	if entry.Status == domain.StatusVoided {
		return apperror.New("ALREADY_VOIDED", "این سند قبلاً ابطال شده است", 400)
	}

	if err := uc.journals.Void(ctx, tenantID, entryID, userID, reason); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "void",
		UserID:     userID,
		Note:       reason,
	})

	return nil
}
