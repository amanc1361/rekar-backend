package http

import (
	_ "embed"
	"encoding/base64"
)

// فونت‌های فارسی Vazir که مستقیماً در HTMLِ آماده‌ی چاپ embed می‌شوند.
// دلیل: نسخه‌ی PDF توسط Headless Chrome روی سرور رندر می‌شود و آن کانتینر
// هیچ فونت فارسی‌ای نصب ندارد؛ اگر فونت داخل خود HTML نباشد، خروجی به‌جای
// حروف فارسی «مربع خالی» می‌شود. Embed کردن base64 تضمین می‌کند در هر محیطی
// (هم Chrome سرور، هم چاپ مستقیم مرورگر مشتری) فونت درست است.

//go:embed assets/Vazir-Regular.woff2
var vazirRegular []byte

//go:embed assets/Vazir-Bold.woff2
var vazirBold []byte

// vazirFontFaceCSS دو @font-face با data-URI و یک override روی body تولید می‌کند.
// این رشته درون بلوک <style>ِ صفحه‌ی چاپ تزریق می‌شود (بعد از قاعده‌ی body
// موجود، تا خانواده‌ی فونت را بازنویسی کند).
var vazirFontFaceCSS = buildVazirCSS()

func buildVazirCSS() string {
	reg := base64.StdEncoding.EncodeToString(vazirRegular)
	bold := base64.StdEncoding.EncodeToString(vazirBold)
	return `
  @font-face{font-family:'Vazir';font-style:normal;font-weight:400;font-display:block;` +
		`src:url(data:font/woff2;base64,` + reg + `) format('woff2');}
  @font-face{font-family:'Vazir';font-style:normal;font-weight:700;font-display:block;` +
		`src:url(data:font/woff2;base64,` + bold + `) format('woff2');}
  body{font-family:'Vazir','Tahoma','Iranian Sans',Arial,sans-serif;}
`
}
