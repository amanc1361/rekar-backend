package usecase

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// ─── تشخیص خودکار سلسله‌مراتب سرفصل‌ها از روی کدها ──────────────────
//
// در کدینگ استاندارد، کد والد یک پیشوندِ کد فرزند است:
//   1        → گروه/کل
//   10       → والدش 1
//   101      → والدش 10
//   1011     → والدش 101
//
// این فایل به‌گونه‌ای والد و سطح را خودکار تشخیص می‌دهد که کاربر
// لازم نباشد ستون «کد والد» یا «سطح» را دستی پر کند.

// AutoAccountInput — ورودی ساده‌ی کاربر: فقط کد و عنوان (+ ماهیت اختیاری)
type AutoAccountInput struct {
	Code        string
	Title       string
	BalanceType int // 0=نامشخص، 1=بدهکار، 2=بستانکار (اختیاری)
}

// normalizePersian — حروف و ارقام عربی را به فارسی استاندارد تبدیل می‌کند.
// خروجی نرم‌افزارهایی مثل سپیدار اغلب «ك» و «ي» عربی دارند که باید به
// «ک» و «ی» فارسی تبدیل شوند تا جستجو و نمایش درست کار کند.
func normalizePersian(s string) string {
	repl := map[rune]rune{
		'ك': 'ک', // کاف عربی → کاف فارسی
		'ي': 'ی', // یای عربی → یای فارسی
		'ﻱ': 'ی', 'ﻲ': 'ی', 'ﻰ': 'ی',
		'ﻙ': 'ک', 'ﻚ': 'ک', 'ﻛ': 'ک', 'ﻜ': 'ک',
		'ة': 'ه', // تای گرد
		'٠': '۰', '١': '۱', '٢': '۲', '٣': '۳', '٤': '۴',
		'٥': '۵', '٦': '۶', '٧': '۷', '٨': '۸', '٩': '۹',
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if e, ok := repl[r]; ok {
			out = append(out, e)
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

// normalizeCode — کد را نرمال می‌کند: ارقام فارسی/عربی → انگلیسی و حذف فاصله
func normalizeCode(s string) string {
	repl := map[rune]rune{
		'۰': '0', '۱': '1', '۲': '2', '۳': '3', '۴': '4',
		'۵': '5', '۶': '6', '۷': '7', '۸': '8', '۹': '9',
		'٠': '0', '١': '1', '٢': '2', '٣': '3', '٤': '4',
		'٥': '5', '٦': '6', '٧': '7', '٨': '8', '٩': '9',
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == ' ' || r == '\u200c' {
			continue
		}
		if e, ok := repl[r]; ok {
			out = append(out, e)
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

// resolveHierarchy — از روی فهرست کدها، والد و سطح هر حساب را تعیین می‌کند
// و خروجی را به SepidarAccountRow (با ParentFullCode و Type پرشده) تبدیل می‌کند.
//
// قواعد:
//   - والدِ هر کد = طولانی‌ترین کدِ دیگری در فهرست که پیشوندِ این کد باشد.
//   - اگر هیچ والدی در فهرست نباشد، حساب یک ریشه است (Type=1).
//   - سطح (Type) = عمق در درخت + 1، با سقف 3 (کل/معین/تفصیلی).
//     یعنی ریشه‌ها Type 1، فرزندانشان Type 2، و بقیه Type 3.
//   - فقط برگ‌ها (حساب‌های بدون فرزند) قابل‌ثبت (تفصیلی، Type 3) می‌شوند.
func resolveHierarchy(inputs []AutoAccountInput) []SepidarAccountRow {
	// پاک‌سازی و یکتاسازی کدها
	type item struct {
		code    string
		title   string
		balance int
	}
	items := make([]item, 0, len(inputs))
	codeSet := map[string]bool{}
	for _, in := range inputs {
		code := normalizeCode(in.Code)
		title := normalizePersian(strings.TrimSpace(in.Title))
		if code == "" || title == "" || codeSet[code] {
			continue
		}
		codeSet[code] = true
		items = append(items, item{code: code, title: title, balance: in.BalanceType})
	}

	// مرتب‌سازی بر اساس طول کد (کوتاه‌تر = والد، اول می‌آید)
	sort.SliceStable(items, func(i, j int) bool {
		if len(items[i].code) != len(items[j].code) {
			return len(items[i].code) < len(items[j].code)
		}
		return items[i].code < items[j].code
	})

	// تشخیص والد هر کد: طولانی‌ترین کدِ دیگری که پیشوندِ این کد باشد
	parentOf := map[string]string{}     // code → parentCode ("" یعنی ریشه)
	hasChild := map[string]bool{}       // آیا این کد فرزندی دارد؟
	for _, it := range items {
		best := ""
		for _, other := range items {
			if other.code == it.code {
				continue
			}
			// other باید پیشوندِ it باشد و کوتاه‌تر
			if len(other.code) < len(it.code) && strings.HasPrefix(it.code, other.code) {
				if len(other.code) > len(best) {
					best = other.code
				}
			}
		}
		parentOf[it.code] = best
		if best != "" {
			hasChild[best] = true
		}
	}

	// محاسبه‌ی عمق (depth) هر کد با پیمایش زنجیره‌ی والد
	depthOf := map[string]int{}
	var depth func(code string) int
	depth = func(code string) int {
		if d, ok := depthOf[code]; ok {
			return d
		}
		p := parentOf[code]
		if p == "" {
			depthOf[code] = 0
			return 0
		}
		d := depth(p) + 1
		depthOf[code] = d
		return d
	}
	for _, it := range items {
		depth(it.code)
	}

	// تبدیل به SepidarAccountRow
	out := make([]SepidarAccountRow, 0, len(items))
	for _, it := range items {
		d := depthOf[it.code]
		// سطح: ریشه=1، سپس +1 برای هر لایه، سقف 3
		level := d + 1
		if level > 3 {
			level = 3
		}
		// اگر فرزند ندارد، حتماً تفصیلی (قابل‌ثبت) — حتی اگر عمق کم باشد،
		// یک برگ باید قابل‌ثبت باشد. اما برای حفظ ساختار کل/معین/تفصیلی،
		// برگ‌ها را تفصیلی (3) و غیربرگ‌ها را بر اساس عمق علامت می‌زنیم.
		if !hasChild[it.code] {
			level = 3
		} else if level >= 3 {
			// یک حساب با فرزند نمی‌تواند تفصیلی باشد → معین
			level = 2
		}
		out = append(out, SepidarAccountRow{
			Code:           it.code,
			FullCode:       it.code,
			Title:          it.title,
			Type:           level,
			ParentFullCode: parentOf[it.code],
			BalanceType:    it.balance,
		})
	}
	return out
}

// ImportAccountsAuto — ایمپورت سرفصل‌ها با تشخیص خودکار والد و سطح.
// کاربر فقط کد و عنوان (و در صورت تمایل ماهیت) می‌دهد؛ سلسله‌مراتب از روی
// کدها ساخته می‌شود و سپس همان منطق امن ImportAccounts اجرا می‌گردد.
func (uc *SepidarImportUseCase) ImportAccountsAuto(
	ctx context.Context,
	tenantID uuid.UUID,
	inputs []AutoAccountInput,
	dryRun bool,
) (*SepidarImportResult, error) {
	rows := resolveHierarchy(inputs)
	return uc.ImportAccounts(ctx, tenantID, rows, dryRun)
}
