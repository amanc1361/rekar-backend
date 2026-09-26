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

// Execute — confirmReserved: کاربر هشدار حذف سرفصل رزرو را دیده و تأیید کرده
func (uc *DeleteUseCase) Execute(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID, confirmReserved bool) error {
	acc, err := uc.accounts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}

	if acc.IsSystem || acc.Level == 0 {
		return apperror.New("GROUP_FIXED", "گروه‌های حساب ثابت‌اند و حذف نمی‌شوند", 400)
	}
	if acc.Rsv && !confirmReserved {
		return errReservedConfirm
	}

	if hasChildren, err := uc.accounts.HasChildren(ctx, tenantID, id); err != nil {
		return err
	} else if hasChildren {
		return apperror.New("ACCOUNT_HAS_CHILDREN",
			"حسابی که زیرحساب دارد قابل حذف نیست", 400)
	}

	if hasLines, err := uc.accounts.HasJournalLines(ctx, tenantID, id); err != nil {
		return err
	} else if hasLines {
		return apperror.New("ACCOUNT_IN_USE",
			"این حساب در اسناد حسابداری استفاده شده — به‌جای حذف، غیرفعالش کنید", 400)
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

// errReservedConfirm — ویرایش یا حذف سرفصل رزرو بدون تأیید صریح.
// فرانت با دیدن این کد هشدار جدی نشان می‌دهد و با تأیید کاربر دوباره
// درخواست می‌فرستد.
var errReservedConfirm = apperror.New("RESERVED_CONFIRM_REQUIRED",
	"این سرفصل توسط برنامه ساخته شده و ممکن است ماژول‌های دیگر به آن وابسته باشند. برای ادامه، باید تأیید کنید", 409)
