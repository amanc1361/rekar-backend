package journal

import (
	"context"
	"fmt"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ErrAutoVoucherConfirm — سند خودکار بدون تأیید صریح کاربر ویرایش/حذف نمی‌شود
const ErrAutoVoucherConfirm = "AUTO_VOUCHER_CONFIRM_REQUIRED"

type autoConfirmKey struct{}

// WithAutoVoucherConfirmed — کاربر هشدار سند خودکار را دیده و تأیید کرده است
func WithAutoVoucherConfirmed(ctx context.Context) context.Context {
	return context.WithValue(ctx, autoConfirmKey{}, true)
}

func autoVoucherConfirmed(ctx context.Context) bool {
	v, _ := ctx.Value(autoConfirmKey{}).(bool)
	return v
}

// ensureEngineVoucherConfirmed — سند خودکار (ساخته‌ی موتور ثبت از مدرک مبدأ مثل
// رسید و حواله) در حسابداری قابل ویرایش، حذف و ابطال است، ولی فقط با تأیید
// صریح کاربر: تغییر دستی آن ممکن است با مدرک مبدأ ناهماهنگ شود، و ثبت مجدد
// مدرک مبدأ (مثلاً ویرایش رسید) سند را دوباره از قالب می‌سازد.
func ensureEngineVoucherConfirmed(ctx context.Context, e *domain.JournalEntry, action string) error {
	if e.MergedIntoEntryID != nil {
		return apperror.New("ENTRY_MERGED", "این سند ادغام شده است؛ ابتدا ادغام را بازگردانید", 409)
	}
	if e.AggregationReversedAt != nil {
		return apperror.New("AGGREGATION_REVERSED", "این ادغام بازگردانده شده است", 409)
	}
	if e.Source == domain.SourceAggregated && (action == "حذف" || action == "ابطال") {
		return apperror.New("UNDO_AGGREGATION_REQUIRED", "برای حذف سند ادغامی از بازگردانی ادغام استفاده کنید", 409)
	}
	if !e.IsEngineGenerated() || autoVoucherConfirmed(ctx) {
		return nil
	}
	src := e.PostingDocumentTypeTitle
	if e.SourceDocumentNumber != "" {
		src += " شماره " + e.SourceDocumentNumber
	}
	return apperror.New(ErrAutoVoucherConfirm,
		fmt.Sprintf("این سند جزو اسناد اتوماتیک می‌باشد (از «%s»). %s آن ممکن است در سازگاری داده‌ها ناهماهنگی ایجاد کند.", src, action), 409)
}
