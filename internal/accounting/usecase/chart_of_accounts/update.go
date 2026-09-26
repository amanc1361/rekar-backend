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

	// گروه‌ها ثابت و غیرقابل تغییرند
	if before.Level == 0 {
		return nil, apperror.New("GROUP_FIXED", "گروه‌های حساب ثابت‌اند و ویرایش نمی‌شوند", 400)
	}
	// سرفصل رزرو (ساخته‌ی برنامه): فقط با تأیید صریح پس از هشدار جدی
	if before.Rsv && !in.ConfirmReserved {
		return nil, errReservedConfirm
	}
	// ماهیت (atr) فقط در سطح کل معنا دارد
	if before.Level != 1 {
		in.Atr = nil
	} else if in.Atr != nil && (*in.Atr < 1 || *in.Atr > 3) {
		return nil, apperror.New("INVALID_ATR", "ماهیت نامعتبر است", 400)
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
