package http

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/chromedp/cdproto/io"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// ── PDF renderer مبتنی بر Headless Chrome ────────────────────────────
//
// چرا این‌طور؟ مشکل چاپِ حجم بالا این بود که مرورگرِ مشتری کل DOM و کل کار
// چاپ را یکجا می‌ساخت و هنگ می‌کرد. راه‌حل: رندر PDF روی سرور توسط یک Chrome
// بدون‌سر. مشتری فقط یک فایل PDF می‌گیرد (نمایشگر PDF سیستم‌عامل صفحات را
// به‌صورت lazy مدیریت می‌کند و هیچ‌وقت هنگ نمی‌کند).
//
// نکته‌ی مقیاس‌پذیری: به‌جای بافر کردن HTML در حافظه‌ی اپ، به Chrome می‌گوییم
// «همان endpoint استریمیِ موجود (.../journal-ledger/print) را باز کن». پس
// HTML همچنان استریم می‌شود (حافظه‌ی اپ ثابت)، Chrome آن را به PDF تبدیل
// می‌کند، و ما PDF را به‌صورت stream (chunk‌به‌chunk) به مشتری می‌فرستیم.
//
// راه‌اندازی: کانتینر chromedp/headless-shell کنار اپ اجرا شود و متغیر محیطی
// CHROME_REMOTE_URL=http://chrome:9222 ست شود. اگر ست نباشد، getPDFRenderer
// مقدار nil برمی‌گرداند و endpointِ PDF خطای واضح می‌دهد (چاپ HTML قدیمی
// همچنان به‌عنوان fallback در دسترس است).

type chromePDF struct {
	allocCtx context.Context
}

var (
	pdfOnce sync.Once
	pdfInst *chromePDF
)

// getPDFRenderer یک singletonِ اتصال به Chrome راه‌دور برمی‌گرداند (lazy).
// اگر CHROME_REMOTE_URL خالی باشد nil برمی‌گرداند.
func getPDFRenderer() *chromePDF {
	pdfOnce.Do(func() {
		remote := os.Getenv("CHROME_REMOTE_URL")
		if remote == "" {
			return
		}
		// allocatorِ راه‌دور برای کل عمر برنامه باز می‌ماند؛ هر درخواست یک
		// tab (target) جدا می‌سازد و پس از کار می‌بندد.
		allocCtx, _ := chromedp.NewRemoteAllocator(context.Background(), remote)
		pdfInst = &chromePDF{allocCtx: allocCtx}
	})
	return pdfInst
}

// renderURLToPDF به Chrome می‌گوید targetURL را با هدرهای داده‌شده باز کند،
// منتظر آماده‌شدن فونت‌ها بماند، سپس PDF را به‌صورت stream در w بنویسد.
// هدرهای پاسخ (Content-Type و ...) دقیقاً پیش از نوشتنِ اولین بایت ست می‌شوند
// تا در صورت خطای پیش از رندر، بتوان پاسخ خطای تمیز فرستاد.
func (c *chromePDF) renderURLToPDF(
	reqCtx context.Context,
	targetURL string,
	headers map[string]interface{},
	w http.ResponseWriter,
	filename string,
) error {
	// tab جدید از allocatorِ راه‌دور
	tabCtx, cancelTab := chromedp.NewContext(c.allocCtx)
	defer cancelTab()

	// سقف زمانی محافظه‌کارانه برای حجم‌های خیلی بزرگ
	runCtx, cancelTO := context.WithTimeout(tabCtx, 6*time.Minute)
	defer cancelTO()

	// اگر مشتری قطع کرد، رندر را هم لغو کن (منابع Chrome آزاد شود)
	go func() {
		select {
		case <-reqCtx.Done():
			cancelTO()
		case <-runCtx.Done():
		}
	}()

	return chromedp.Run(runCtx,
		network.Enable(),
		network.SetExtraHTTPHeaders(network.Headers(headers)),
		chromedp.Navigate(targetURL),
		// منتظر بمان تا فونت‌های embed‌شده لود شوند تا متن فارسی درست رندر شود.
		chromedp.Evaluate(`document.fonts.ready`, nil, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
			return p.WithAwaitPromise(true)
		}),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, stream, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true). // به @page { size:A4 landscape } احترام بگذار
				WithLandscape(true).
				WithTransferMode(page.PrintToPDFTransferModeReturnAsStream).
				Do(ctx)
			if err != nil {
				return err
			}
			defer func() { _ = io.Close(stream).Do(ctx) }()

			// اکنون که استریم آماده است، هدرهای پاسخ را ست کن و chunk‌ها را بنویس.
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `inline; filename="`+filename+`"`)
			w.Header().Set("Cache-Control", "no-store")
			flusher, _ := w.(http.Flusher)

			// نکته: io.Read در این نسخه فلگ base64Encoded را برنمی‌گرداند، اما
			// استریمِ PrintToPDF همیشه باینریِ base64 است؛ پس هر chunk را decode
			// می‌کنیم. هر پاسخِ Read یک قطعه‌ی base64ِ مستقل (padded) است، لذا
			// decodeِ هر chunk به‌تنهایی درست است.
			const chunkSize = 1 << 20 // 1MB
			for {
				data, eof, rerr := io.Read(stream).WithSize(chunkSize).Do(ctx)
				if rerr != nil {
					return rerr
				}
				if data != "" {
					chunk, derr := base64.StdEncoding.DecodeString(data)
					if derr != nil {
						return derr
					}
					if _, werr := w.Write(chunk); werr != nil {
						return werr
					}
					if flusher != nil {
						flusher.Flush()
					}
				}
				if eof {
					break
				}
			}
			return nil
		}),
	)
}
