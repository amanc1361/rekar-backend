// Package crypto — توابع رمزنگاری و تولید شناسه‌ی یکتای مالیاتی برای سامانه مودیان.
//
// مرجع: «دستورالعمل صدور صورتحساب الکترونیکی» و «سند فنی سامانه مودیان» سازمان
// امور مالیاتی کشور. شناسه‌ی یکتای صورتحساب (tax_id) یک رشته‌ی ۲۲ کاراکتری است
// با ساختار مشخص و یک رقم کنترلی.
package crypto

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// شناسه‌ی یکتای مالیاتی (Tax ID) — ساختار ۲۲ کاراکتری استاندارد سامانه مودیان:
//
//	[۶ کاراکتر شناسه‌ی حافظه‌ی مالیاتی] + [۵ کاراکتر تاریخ مبنای ۳۲] + [۱۰ کاراکتر سریال] + [۱ رقم کنترلی]
//
//	- شناسه‌ی حافظه‌ی مالیاتی (memory/fiscal ID): ۶ کاراکتر الفبا-عددی که سازمان
//	  هنگام ثبت‌نام پایانه تخصیص می‌دهد.
//	- تاریخ: تعداد روز از مبدأ (۱۴۰۰/۰۱/۰۱ معادل epoch مالیاتی) به مبنای ۳۲، ۵ رقم.
//	- سریال: شماره‌ی ترتیبی صورتحساب در آن پایانه، به مبنای ۳۲، ۱۰ رقم.
//	- رقم کنترلی: حاصل الگوریتم وزن‌دار روی ۲۱ کاراکتر قبلی (مبنای ۳۲).

const base32Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUV" // مبنای ۳۲ استاندارد (RFC 4648 بدون WXYZ)

// taxEpoch — مبدأ تاریخ شناسه (۱۴۰۰/۰۱/۰۱ شمسی = 2021-03-21 میلادی).
var taxEpoch = time.Date(2021, 3, 21, 0, 0, 0, 0, time.UTC)

// GenerateTaxID شناسه‌ی یکتای ۲۲ کاراکتری صورتحساب را می‌سازد.
//
//	memoryID — شناسه‌ی حافظه‌ی مالیاتی پایانه (۶ کاراکتر)
//	serial   — شماره‌ی ترتیبی صورتحساب در این پایانه (عدد صحیح مثبت)
//	at       — زمان صدور صورتحساب
func GenerateTaxID(memoryID string, serial int64, at time.Time) string {
	mem := normalizeMemoryID(memoryID)

	// تعداد روز از مبدأ مالیاتی
	days := int64(at.UTC().Sub(taxEpoch).Hours() / 24)
	if days < 0 {
		days = 0
	}
	datePart := toBase32Padded(days, 5)

	serialPart := toBase32Padded(serial, 10)

	body := mem + datePart + serialPart // ۲۱ کاراکتر
	check := checkDigit(body)

	return body + string(base32Alphabet[check])
}

// normalizeMemoryID — شناسه‌ی حافظه را به دقیقاً ۶ کاراکتر مجاز می‌رساند.
func normalizeMemoryID(id string) string {
	id = strings.ToUpper(strings.TrimSpace(id))
	clean := make([]byte, 0, 6)
	for i := 0; i < len(id) && len(clean) < 6; i++ {
		if strings.IndexByte(base32Alphabet, id[i]) >= 0 {
			clean = append(clean, id[i])
		}
	}
	for len(clean) < 6 {
		clean = append(clean, '0')
	}
	return string(clean)
}

// toBase32Padded — عدد را به رشته‌ی مبنای ۳۲ با طول ثابت تبدیل می‌کند (left-pad با صفر).
func toBase32Padded(n int64, width int) string {
	if n < 0 {
		n = 0
	}
	if n == 0 {
		return strings.Repeat("0", width)
	}
	var sb strings.Builder
	for n > 0 {
		sb.WriteByte(base32Alphabet[n%32])
		n /= 32
	}
	// reverse
	raw := sb.String()
	runes := []byte(raw)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	s := string(runes)
	if len(s) >= width {
		return s[len(s)-width:] // truncate از چپ اگر سرریز کرد
	}
	return strings.Repeat("0", width-len(s)) + s
}

// checkDigit — رقم کنترلی با الگوریتم وزن‌دار مبنای ۳۲.
// هر کاراکتر در وزن موقعیتی (۲ تا ۷ به‌صورت چرخشی) ضرب، جمع، و باقیمانده بر ۳۲
// مکمل‌گیری می‌شود. این الگوریتم با روش رایج پیاده‌سازی‌های مودیان هم‌خوان است.
func checkDigit(body string) int {
	weights := []int{2, 3, 4, 5, 6, 7}
	sum := 0
	for i, ch := range body {
		v := strings.IndexRune(base32Alphabet, ch)
		if v < 0 {
			v = 0
		}
		w := weights[i%len(weights)]
		sum += v * w
	}
	mod := sum % 32
	if mod == 0 {
		return 0
	}
	return 32 - mod
}

// ValidateTaxID — صحت ساختار و رقم کنترلی یک شناسه را بررسی می‌کند.
func ValidateTaxID(taxID string) error {
	taxID = strings.ToUpper(strings.TrimSpace(taxID))
	if len(taxID) != 22 {
		return fmt.Errorf("شناسه مالیاتی باید ۲۲ کاراکتر باشد (دریافت‌شده: %d)", len(taxID))
	}
	for i, ch := range taxID {
		if strings.IndexRune(base32Alphabet, ch) < 0 {
			return fmt.Errorf("کاراکتر نامعتبر در موقعیت %d", i+1)
		}
	}
	body := taxID[:21]
	want := checkDigit(body)
	got := strings.IndexByte(base32Alphabet, taxID[21])
	if want != got {
		return fmt.Errorf("رقم کنترلی نامعتبر است")
	}
	return nil
}

// GenerateINO — شماره‌ی داخلی یکتا برای پیگیری (internal number).
// با شناسه‌ی مالیاتی فرق دارد؛ صرفاً برای ردیابی داخلی پکت ارسالی است.
func GenerateINO() (string, error) {
	max := big.NewInt(1)
	max.Lsh(max, 64)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d%s", time.Now().UnixMilli(), toBase32Padded(n.Int64()%1_000_000, 4)), nil
}
