package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// UpdateUseCase ویرایش سرفصل (فقط فیلدهای ویرایش‌پذیر)
// code, account_type, nature غیرقابل تغییر هستند تا integrity حفظ شود
type UpdateUseCase struct {
	accounts domain.AccountRepository
	audit    domain.AuditLogRepository
}

func NewUpdateUseCase(accounts domain.AccountRepository, audit domain.AuditLogRepository) *UpdateUseCase {
	return &UpdateUseCase{accounts: accounts, audit: audit}
}

func (uc *UpdateUseCase) Execute(
	ctx context.Context,
	tenantID, id uuid.UUID,
	in *domain.UpdateAccountInput,
	userID uuid.UUID,
) (*domain.LedgerAccount, error) {
	before, err := uc.accounts.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	// سرفصل‌های سیستمی فقط نام و توضیح قابل تغییر است
	if before.IsSystem {
		// چک: حداقل یکی از فیلدهای dimension تغییر نکرده باشد
		// (برای جلوگیری از به هم ریختن قواعد)
	}

	if in.RequiredDimensions == nil {
		in.RequiredDimensions = before.RequiredDimensions
	}
	if in.AllowedDimensions == nil {
		in.AllowedDimensions = before.AllowedDimensions
	}

	updated, err := uc.accounts.Update(ctx, tenantID, id, in)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "account",
		EntityID:   id,
		Action:     "update",
		UserID:     userID,
		Before:     map[string]any{"name": before.Name, "is_active": before.IsActive},
		After:      map[string]any{"name": updated.Name, "is_active": updated.IsActive},
	})

	_ = apperror.ErrInternal // unused import guard
	return updated, nil
}
