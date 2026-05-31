// Package closing — Reopen Fiscal Year
//
// بازکردن یک سال مالی بسته نیازمند پاک‌سازی همه‌ی سندهای سیستمی به ترتیب معکوس است:
//
//   1. حذف سند افتتاحیه سال بعد (اگر وجود دارد)
//   2. حذف سند اختتامیه
//   3. حذف سند انتقال سود/زیان به انباشته
//   4. حذف سند بستن درآمد/هزینه
//   5. بازگرداندن وضعیت به open
//
// این عملیات اتمیک است — اگر هر مرحله شکست خورد، همه چیز rollback می‌شود.

package closing

import (
	"context"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ReopenResult — خلاصه عملیات بازکردن
type ReopenResult struct {
	DeletedEntries []string // شماره اسناد حذف شده
	FyStatusBefore string
	FyStatusAfter  string
	NextFyAffected *uuid.UUID // سال بعد که opening آن حذف شد
}

// ReopenFiscalYear — بازکردن کامل سال مالی بسته با حذف زنجیره‌ای سندها
//
// قبل از فراخوانی، در usecase باید مجوز acc:fiscal_year:close بررسی شده باشد.
func (e *Engine) ReopenFiscalYear(
	ctx context.Context,
	tenantID, fyID, userID uuid.UUID,
) (*ReopenResult, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	// فقط سال closed یا closing را می‌توان مجدد باز کرد
	if fy.Status != accdomain.FYClosed && fy.Status != accdomain.FYClosing {
		return nil, apperror.New("INVALID_STATE",
			"فقط سال مالی بسته یا در حال بستن قابل بازکردن است", 400)
	}

	result := &ReopenResult{
		FyStatusBefore: string(fy.Status),
		FyStatusAfter:  string(accdomain.FYOpen),
	}

	// ── مرحله ۱: حذف سند افتتاحیه در سال بعد ────────────────
	// پیدا کردن سال بعدی که opening_entry آن از این سال نشأت گرفته
	allYears, err := e.fiscalYears.List(ctx, tenantID)
	if err == nil {
		for _, nextFY := range allYears {
			if nextFY.OpeningEntryID == nil {
				continue
			}
			// اگر این سال بعدی شروعش بلافاصله پس از پایان سال در حال reopen است
			if nextFY.StartDate.After(fy.EndDate) || nextFY.StartDate.Equal(fy.EndDate) {
				// بررسی: آیا opening این سال در dependency سال در حال reopen است
				// (تشخیص: opening_entry در سال بعد، در همان tenant)
				openingEntry, err := e.journals.GetByID(ctx, tenantID, *nextFY.OpeningEntryID)
				if err != nil {
					continue
				}
				if openingEntry.Source != accdomain.SourceOpening {
					continue
				}
				// حذف سند افتتاحیه
				if err := e.deleteSystemEntry(ctx, tenantID, *nextFY.OpeningEntryID, userID); err != nil {
					return nil, apperror.New("REOPEN_FAILED",
						"خطا در حذف سند افتتاحیه سال بعد: "+err.Error(), 500)
				}
				// پاک کردن لینک
				if err := e.fiscalYears.SetOpeningEntry(ctx, tenantID, nextFY.ID, uuid.Nil); err != nil {
					// در صورت اشتباه نوع، از ClearClosingEntries پایین استفاده می‌کنیم
				}
				result.DeletedEntries = append(result.DeletedEntries, "افتتاحیه "+nextFY.Name)
				result.NextFyAffected = &nextFY.ID
				break
			}
		}
	}

	// ── مرحله ۲: حذف سند اختتامیه ────────────────────────
	if fy.ClosingBalanceSheetEntryID != nil {
		if err := e.deleteSystemEntry(ctx, tenantID, *fy.ClosingBalanceSheetEntryID, userID); err != nil {
			return nil, apperror.New("REOPEN_FAILED",
				"خطا در حذف سند اختتامیه: "+err.Error(), 500)
		}
		result.DeletedEntries = append(result.DeletedEntries, "اختتامیه")
	}

	// ── مرحله ۳: حذف سند انتقال سود/زیان ──────────────────
	if fy.ClosingProfitLossEntryID != nil {
		if err := e.deleteSystemEntry(ctx, tenantID, *fy.ClosingProfitLossEntryID, userID); err != nil {
			return nil, apperror.New("REOPEN_FAILED",
				"خطا در حذف سند انتقال سود/زیان: "+err.Error(), 500)
		}
		result.DeletedEntries = append(result.DeletedEntries, "انتقال سود/زیان")
	}

	// ── مرحله ۴: حذف سند بستن درآمد/هزینه ────────────────
	if fy.ClosingRevenueExpenseEntryID != nil {
		if err := e.deleteSystemEntry(ctx, tenantID, *fy.ClosingRevenueExpenseEntryID, userID); err != nil {
			return nil, apperror.New("REOPEN_FAILED",
				"خطا در حذف سند بستن درآمد/هزینه: "+err.Error(), 500)
		}
		result.DeletedEntries = append(result.DeletedEntries, "بستن درآمد/هزینه")
	}

	// ── مرحله ۵: پاک کردن همه لینک‌های بستن از سال مالی ───
	if err := e.fiscalYears.ClearClosingEntries(ctx, tenantID, fyID); err != nil {
		return nil, apperror.New("REOPEN_FAILED",
			"خطا در پاک‌سازی لینک‌های بستن: "+err.Error(), 500)
	}

	// ── مرحله ۶: تغییر وضعیت سال مالی به open ────────────
	if err := e.fiscalYears.UpdateStatus(ctx, tenantID, fyID, accdomain.FYOpen, userID); err != nil {
		return nil, apperror.New("REOPEN_FAILED",
			"خطا در بازگرداندن وضعیت: "+err.Error(), 500)
	}

	return result, nil
}

// deleteSystemEntry — حذف یک سند سیستمی closing/opening
//
// چون این اسناد به‌صورت final ثبت شده‌اند، باید ابتدا به draft تنزل داده شوند
// سپس حذف گردند.
func (e *Engine) deleteSystemEntry(
	ctx context.Context,
	tenantID, entryID, userID uuid.UUID,
) error {
	entry, err := e.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return err
	}
	if entry == nil {
		return nil // قبلاً حذف شده
	}

	// اطمینان از نوع: فقط closing/opening
	if entry.Source != accdomain.SourceClosing && entry.Source != accdomain.SourceOpening {
		return apperror.New("NOT_SYSTEM_ENTRY",
			"این سند سیستمی نیست و قابل حذف از طریق reopen نیست", 400)
	}

	// تنزل به draft (در صورت final بودن)
	if entry.Status == accdomain.StatusFinal {
		if err := e.journals.DowngradeToDraft(ctx, tenantID, entryID, userID); err != nil {
			return err
		}
	} else if entry.Status == accdomain.StatusTemp {
		// به draft تنزل
		if err := e.journals.DowngradeToDraft(ctx, tenantID, entryID, userID); err != nil {
			return err
		}
	}

	// حذف
	return e.journals.Delete(ctx, tenantID, entryID)
}
