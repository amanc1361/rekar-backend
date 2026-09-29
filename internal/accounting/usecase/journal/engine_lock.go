package journal

import (
	"fmt"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ensureNotEngineVoucher — سند خودکار موتور ثبت سند در فرم دستی قفل است.
//
// اگر حسابدار آن را دستی تغییر دهد یا حذف کند، ثبت دوباره‌ی مدرک مبدأ
// تغییراتش را بی‌صدا بازنویسی می‌کرد (یا عملیات مالیِ تأییدشده بدون سند
// می‌ماند). اصلاح فقط از مدرک مبدأ. دائم کردن و سند معکوس مجازند — روند
// عادی حسابداری‌اند و محتوای سند را عوض نمی‌کنند.
func ensureNotEngineVoucher(e *domain.JournalEntry, action string) error {
	if !e.IsEngineGenerated() {
		return nil
	}
	src := e.PostingDocumentTypeTitle
	if e.SourceDocumentNumber != "" {
		src += " شماره " + e.SourceDocumentNumber
	}
	return apperror.New("AUTO_VOUCHER_LOCKED",
		fmt.Sprintf("این سند به‌صورت خودکار از «%s» ساخته شده و %s آن در حسابداری ممکن نیست؛ مدرک مبدأ را اصلاح کنید", src, action), 409)
}
