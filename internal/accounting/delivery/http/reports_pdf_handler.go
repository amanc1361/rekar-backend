package http

import (
	"errors"
	"github.com/saas-accounting/backend/internal/shared/pdfrender"
	"net/http"
	"os"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// JournalLedgerPrintPDF — GET /accounting/reports/journal-ledger/print.pdf
//
// نسخه‌ی PDFِ دفتر روزنامه که روی سرور توسط Headless Chrome تولید می‌شود.
// برخلاف نسخه‌ی HTML (که چاپ را به مرورگرِ مشتری می‌سپرد و در حجم بالا هنگ
// می‌کرد)، اینجا مشتری فقط یک فایل PDF دریافت می‌کند و هیچ DOM/کار چاپی روی
// دستگاه او ساخته نمی‌شود. مناسب حجم‌های بسیار بزرگ و مشتریِ پشتِ اینترنت.
func (h *Handler) JournalLedgerPrintPDF(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	// اعتبارسنجیِ زودهنگام پارامترها (همان قواعد نسخه‌ی HTML)
	if _, err := parseReportFilter(r, tenantID); err != nil {
		response.Error(w, err)
		return
	}

	renderer := pdfrender.Get()
	if renderer == nil {
		response.Error(w, apperror.ErrInternal.Wrap(
			errors.New("سرویس تولید PDF پیکربندی نشده است (CHROME_REMOTE_URL ست نشده)")))
		return
	}

	// آدرسی که Chrome باید از داخل شبکه‌ی داکر به آن دسترسی داشته باشد.
	selfURL := os.Getenv("APP_SELF_URL")
	if selfURL == "" {
		selfURL = "http://localhost:8080"
	}

	// همان endpoint استریمیِ HTML را هدف می‌گیریم؛ auto=0 تا اسکریپتِ
	// window.print()ِ سمت‌مرورگر اجرا نشود (Chrome خودش printToPDF می‌کند).
	q := r.URL.Query()
	q.Set("auto", "0")
	target := selfURL + "/api/v1/accounting/reports/journal-ledger/print?" + q.Encode()

	// همان اعتبارنامه‌های درخواستِ جاری را به Chrome می‌سپاریم تا endpointِ
	// محافظت‌شده را باز کند (بدون نیاز به توکنِ جداگانه).
	headers := map[string]interface{}{
		"Authorization": r.Header.Get("Authorization"),
		"X-Tenant-ID":   r.Header.Get("X-Tenant-ID"),
	}

	if err := renderer.RenderURLToPDF(r.Context(), target, headers, w, "journal-ledger.pdf"); err != nil {
		// در حالت شکستِ پیش از نوشتنِ اولین بایت (Chrome در دسترس نیست، خطای
		// navigation و ...) پاسخ خطای تمیز فرستاده می‌شود.
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
}
