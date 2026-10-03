// Package official — اتصال مستقیم به API رسمی سامانه مودیان مطابق «دستورالعمل فنی نحوه اتصال به
// سامانه مودیان» (RC_TICS.IS_V01، خرداد ۱۴۰۱): نرمال‌سازی، امضا، رمزگذاری، فراخوانی متدها.
package official

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Normalize — نرمال‌سازی بند ۶-۲-۱ و پیوست ۱-۱ (CryptoUtils.normalJson):
//   - سرآیندها با بدنه در یک شی ادغام می‌شوند (سرآیند هم‌نام جایگزین می‌شود)؛
//   - شی به کلید-مقدار تخت می‌شود (کلید = مسیر با «.»؛ عنصر آرایه = E0، E1، … بدون تغییر ترتیب)؛
//   - کلیدها با Collator انگلیسی جاوا مرتب می‌شوند؛
//   - مقدارها با «#» به هم می‌پیوندند؛ «#» درون مقدار ← «##»؛ null یا "" ← «#» (یعنی «###» بین دو مقدار).
//
// body باید همان JSON ارسالی باشد (نه ساختار Go) تا نمایش عددها دقیقاً مانند خوانش Jackson باشد.
func Normalize(body []byte, headers map[string]string) (string, error) {
	var root any
	if len(bytes.TrimSpace(body)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&root); err != nil {
			return "", fmt.Errorf("normalize: %w", err)
		}
	}
	m := map[string]any{}
	switch v := root.(type) {
	case nil:
	case map[string]any:
		m = v
	case []any: // ریشه‌ی آرایه داخل packets
		m = map[string]any{"packets": v}
	default:
		return "", fmt.Errorf("normalize: ریشه‌ی JSON باید شی یا آرایه باشد")
	}
	for k, v := range headers {
		m[k] = v
	}
	flat := map[string]any{}
	flatten(flat, "", m)
	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool { return collatorLess(keys[i], keys[j]) })
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = javaText(flat[k])
	}
	return strings.Join(parts, "#"), nil
}

func flatten(out map[string]any, prefix string, v any) {
	key := func(k string) string {
		if prefix == "" {
			return k
		}
		return prefix + "." + k
	}
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			flatten(out, key(k), e)
		}
	case []any:
		for i, e := range t {
			flatten(out, key("E"+strconv.Itoa(i)), e)
		}
	default:
		out[prefix] = v
	}
}

// javaText — value.toString() جاوا برای مقدارهای خوانده‌شده با Jackson؛ null و "" ← «#»
func javaText(v any) string {
	var s string
	switch t := v.(type) {
	case nil:
		return "#"
	case string:
		s = t
	case bool:
		s = strconv.FormatBool(t)
	case json.Number:
		s = javaNumber(string(t))
	default:
		s = fmt.Sprint(t)
	}
	if s == "" {
		return "#"
	}
	return strings.ReplaceAll(s, "#", "##")
}

// javaNumber — Jackson: عدد بدون نقطه/توان ← Integer/Long/BigInteger (همان ارقام)؛ وگرنه Double و Double.toString
func javaNumber(lit string) string {
	if !strings.ContainsAny(lit, ".eE") {
		return lit
	}
	f, err := strconv.ParseFloat(lit, 64)
	if err != nil {
		return lit
	}
	return javaDouble(f)
}

// javaDouble — Double.toString: در بازه‌ی [1e-3, 1e7) نمایش اعشاری با دست‌کم یک رقم پس از نقطه؛ وگرنه علمی (1.0E7)
func javaDouble(f float64) string {
	if f == 0 {
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	a := math.Abs(f)
	if a >= 1e-3 && a < 1e7 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(f, 'E', -1, 64) // مثل 1E+07
	mant, exp, _ := strings.Cut(s, "E")
	if !strings.Contains(mant, ".") {
		mant += ".0"
	}
	e, _ := strconv.Atoi(exp)
	return mant + "E" + strconv.Itoa(e)
}

// collatorLess — ترتیب Collator.getInstance(Locale.ENGLISH) جاوا برای کلیدهای ASCII:
// مقایسه‌ی اولیه بی‌حساسیت به بزرگی حروف (نشانه‌ها < رقم‌ها < حروف)، سپس در تساوی، حرف کوچک پیش از بزرگ.
func collatorLess(a, b string) bool {
	pa, pb := primary(a), primary(b)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	if len(pa) != len(pb) {
		return len(pa) < len(pb)
	}
	for i := 0; i < len(a) && i < len(b); i++ { // سوم: کوچک پیش از بزرگ
		la, lb := a[i] >= 'a' && a[i] <= 'z', b[i] >= 'a' && b[i] <= 'z'
		if la != lb {
			return la
		}
	}
	return a < b
}

func primary(s string) []int {
	out := make([]int, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_':
			out[i] = 1
		case c == '-':
			out[i] = 2
		case c == '.':
			out[i] = 3
		case c >= '0' && c <= '9':
			out[i] = 100 + int(c-'0')
		case c >= 'a' && c <= 'z':
			out[i] = 200 + int(c-'a')
		case c >= 'A' && c <= 'Z':
			out[i] = 200 + int(c-'A')
		default:
			out[i] = 10 + int(c)
		}
	}
	return out
}
