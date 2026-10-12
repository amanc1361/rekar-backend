// Package pdfrender — تبدیل صفحه‌ی HTML یک endpoint گزارش به PDF با Headless Chrome (مشترک گزارش‌ها).
package pdfrender

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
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
// CHROME_REMOTE_URL=http://chrome:9222 ست شود. اگر ست نباشد، Get
// مقدار nil برمی‌گرداند و endpointِ PDF خطای واضح می‌دهد (چاپ HTML قدیمی
// همچنان به‌عنوان fallback در دسترس است).

type Renderer struct {
	remote string
}

// Get اگر CHROME_REMOTE_URL ست باشد یک renderer برمی‌گرداند.
func Get() *Renderer {
	remote := os.Getenv("CHROME_REMOTE_URL")
	if remote == "" {
		return nil
	}
	return &Renderer{remote: remote}
}

// resolveChromeURL نام میزبان را با IP جایگزین می‌کند.
//
// DevTools هر درخواستی که هدر Host آن نه IP باشد و نه localhost را رد می‌کند
// («Host header is specified and is not an IP address or localhost»). یعنی
// http://chrome:9222 که نام سرویس داکر است مستقیماً کار نمی‌کند و باید به
// IP همان کانتینر تبدیل شود.
//
// چون IP کانتینر با هر بار ساخته‌شدن دوباره عوض می‌شود، این کار در هر
// درخواست انجام می‌شود و نه یک‌بار در شروع برنامه.
func resolveChromeURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("CHROME_REMOTE_URL نامعتبر است: %w", err)
	}

	host, port := u.Hostname(), u.Port()
	if host == "" || net.ParseIP(host) != nil || host == "localhost" {
		return raw, nil // از قبل قابل قبول است
	}

	ips, err := net.DefaultResolver.LookupIP(context.Background(), "ip4", host)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("آدرس سرویس Chrome (%s) پیدا نشد: %w", host, err)
	}

	u.Host = ips[0].String()
	if port != "" {
		u.Host = net.JoinHostPort(ips[0].String(), port)
	}
	return u.String(), nil
}

// renderURLToPDF به Chrome می‌گوید targetURL را با هدرهای داده‌شده باز کند،
// منتظر آماده‌شدن فونت‌ها بماند، سپس PDF را به‌صورت stream در w بنویسد.
// هدرهای پاسخ (Content-Type و ...) دقیقاً پیش از نوشتنِ اولین بایت ست می‌شوند
// تا در صورت خطای پیش از رندر، بتوان پاسخ خطای تمیز فرستاد.
func (c *Renderer) RenderURLToPDF(
	reqCtx context.Context,
	targetURL string,
	headers map[string]interface{},
	w http.ResponseWriter,
	filename string,
) error {
	return c.render(reqCtx, targetURL, headers, "", true, w, filename)
}

// RenderPageToPDF — صفحه‌ای که با جاوااسکریپت ساخته می‌شود (مثل سند با قالب چاپ در فرانت): پیش از چاپ منتظر می‌ماند تا
// waitSelector ظاهر شود (موتور چاپ آن را پس از پایان صفحه‌بندی می‌گذارد). اندازه و جهت کاغذ از ‎@page‎ خود صفحه.
func (c *Renderer) RenderPageToPDF(reqCtx context.Context, targetURL, waitSelector string, w http.ResponseWriter, filename string) error {
	return c.render(reqCtx, targetURL, map[string]interface{}{}, waitSelector, false, w, filename)
}

func (c *Renderer) render(
	reqCtx context.Context,
	targetURL string,
	headers map[string]interface{},
	waitSelector string,
	landscape bool,
	w http.ResponseWriter,
	filename string,
) error {
	// allocator در هر درخواست ساخته می‌شود تا اگر کانتینر Chrome ری‌استارت
	// شده و IP عوض شده باشد، دوباره resolve شود.
	remote, err := resolveChromeURL(c.remote)
	if err != nil {
		return err
	}
	allocCtx, cancelAlloc := chromedp.NewRemoteAllocator(context.Background(), remote)
	defer cancelAlloc()

	tabCtx, cancelTab := chromedp.NewContext(allocCtx)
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
		chromedp.ActionFunc(func(ctx context.Context) error {
			if waitSelector == "" {
				return nil
			}
			return chromedp.WaitReady(waitSelector, chromedp.ByQuery).Do(ctx)
		}),
		// منتظر بمان تا فونت‌های embed‌شده لود شوند تا متن فارسی درست رندر شود.
		chromedp.Evaluate(`document.fonts.ready`, nil, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
			return p.WithAwaitPromise(true)
		}),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, stream, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true). // به @page { size:A4 landscape } احترام بگذار
				WithLandscape(landscape).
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
