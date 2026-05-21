package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// DeleteUseCase حذف سرفصل
// قواعد:
// 1. سرفصل سیستمی غیرقابل حذف
// 2. سرفصلی که فرزند دارد غیرقابل حذف
// 3. سرفصلی که در ردیف سند استفاده شده غیرقابل حذف
// در همه‌ی موارد بالا، می‌توان is_active = false کرد
type DeleteUseCase struct {
	accounts domain.AccountRepository
	audit    domain.AuditLogRepository
}

func NewDeleteUseCase(accounts domain.AccountRepository, audit domain.AuditLogRepository) *DeleteUseCase {
	return &DeleteUseCase{accounts: accounts, audit: audit}
}

func (uc *DeleteUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	acc, err := uc.accounts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}

	if acc.IsSystem {
		return apperror.New("ACCOUNT_IS_SYSTEM",
			"system accounts cannot be deleted (you can deactivate instead)", 400)
	}

	if hasChildren, err := uc.accounts.HasChildren(ctx, tenantID, id); err != nil {
		return err
	} else if hasChildren {
		return apperror.New("ACCOUNT_HAS_CHILDREN",
			"cannot delete an account that has children", 400)
	}

	if hasLines, err := uc.accounts.HasJournalLines(ctx, tenantID, id); err != nil {
		return err
	} else if hasLines {
		return apperror.New("ACCOUNT_IN_USE",
			"this account has been used in journal entries — deactivate instead", 400)
	}

	if err := uc.accounts.Delete(ctx, tenantID, id); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "account",
		EntityID:   id,
		Action:     "delete",
		UserID:     userID,
		Before:     map[string]any{"code": acc.Code, "name": acc.Name},
	})

	return nil
}
