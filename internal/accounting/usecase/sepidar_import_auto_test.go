package usecase

import "testing"

// TestResolveHierarchy_FourTierNoCap تأیید می‌کند که یک چارت چهارسطحی
// (گروه/کل/معین/تفصیلی) دیگر در سطح فشرده نمی‌شود؛ Type = عمق واقعی + ۱ است
// و هر کد به والدِ پیشوندیِ درست وصل می‌شود. این همان باگی بود که کل و معین را
// «قاطی» می‌کرد (هر دو Type 2 می‌شدند).
func TestResolveHierarchy_FourTierNoCap(t *testing.T) {
	in := []AutoAccountInput{
		{Code: "1", Title: "دارایی‌ها"},
		{Code: "10", Title: "دارایی‌های جاری"},
		{Code: "101", Title: "موجودی نقد و بانک"},
		{Code: "1011", Title: "صندوق ریال"},
	}
	got := indexByCode(resolveHierarchy(in, false))

	cases := []struct {
		code       string
		wantParent string
		wantType   int
	}{
		{"1", "", 1},
		{"10", "1", 2},
		{"101", "10", 3},
		{"1011", "101", 4}, // بدون سقف ۳
	}
	for _, c := range cases {
		r, ok := got[c.code]
		if !ok {
			t.Fatalf("کد %s در خروجی نیست", c.code)
		}
		if r.ParentFullCode != c.wantParent {
			t.Errorf("کد %s: والد=%q، انتظار %q", c.code, r.ParentFullCode, c.wantParent)
		}
		if r.Type != c.wantType {
			t.Errorf("کد %s: Type=%d، انتظار %d", c.code, r.Type, c.wantType)
		}
	}
}

// TestResolveHierarchy_TopIsKol وقتی فایل از سطح «کل» شروع می‌شود (بدون گروه)،
// کوتاه‌ترین کد ریشه می‌شود و بقیه زیرش نست می‌شوند — نه اینکه همه تخت شوند.
func TestResolveHierarchy_TopIsKol(t *testing.T) {
	in := []AutoAccountInput{
		{Code: "11", Title: "کل الف"},
		{Code: "1101", Title: "معین الف"},
		{Code: "110101", Title: "تفصیلی الف"},
	}
	got := indexByCode(resolveHierarchy(in, false))
	if got["11"].ParentFullCode != "" {
		t.Errorf("«11» باید ریشه باشد، والد=%q", got["11"].ParentFullCode)
	}
	if got["1101"].ParentFullCode != "11" {
		t.Errorf("والدِ «1101» باید «11» باشد، شد %q", got["1101"].ParentFullCode)
	}
	if got["110101"].ParentFullCode != "1101" {
		t.Errorf("والدِ «110101» باید «1101» باشد، شد %q", got["110101"].ParentFullCode)
	}
}

// TestResolveHierarchy_NormalizesPersianDigits کدهای با ارقام فارسی باید به
// انگلیسی نرمال شوند تا تطبیق والد و تطبیق بعدیِ اسناد کار کند.
func TestResolveHierarchy_NormalizesPersianDigits(t *testing.T) {
	in := []AutoAccountInput{
		{Code: "۱۰", Title: "کل"},
		{Code: "۱۰۱", Title: "معین"},
	}
	got := indexByCode(resolveHierarchy(in, false))
	if _, ok := got["10"]; !ok {
		t.Fatalf("کد «۱۰» به «10» نرمال نشد")
	}
	if got["101"].ParentFullCode != "10" {
		t.Errorf("والدِ «101» باید «10» باشد، شد %q", got["101"].ParentFullCode)
	}
}

// TestResolveHierarchy_SynthesizesStandardGroup وقتی فایل از سطح «کل» شروع
// می‌شود (بدون گروهِ یک‌رقمی)، گروهِ استاندارد از رقمِ اول ساخته و «کل» زیرش
// نست می‌شود — به‌جای اینکه «کل» خودش گروه شود.
func TestResolveHierarchy_SynthesizesStandardGroup(t *testing.T) {
	in := []AutoAccountInput{
		{Code: "11", Title: "دارایی‌های جاری"}, // کل، بدون گروه در فایل
		{Code: "1101", Title: "صندوق"},
	}
	got := indexByCode(resolveHierarchy(in, true))

	g, ok := got["1"]
	if !ok {
		t.Fatalf("گروهِ «1» ساخته نشد")
	}
	if g.Title != "دارایی‌ها" || g.ParentFullCode != "" || g.Type != 1 {
		t.Errorf("گروهِ ساخته‌شده نادرست است: %+v", g)
	}
	if got["11"].ParentFullCode != "1" {
		t.Errorf("«11» باید زیر گروهِ «1» برود، والد=%q", got["11"].ParentFullCode)
	}
	if got["11"].Type != 2 || got["1101"].Type != 3 {
		t.Errorf("سطوح نادرست: 11=%d 1101=%d (انتظار 2 و 3)", got["11"].Type, got["1101"].Type)
	}
}

// TestResolveHierarchy_DoesNotDuplicateExistingGroup اگر گروهِ یک‌رقمی از قبل
// در فایل باشد، نباید تکراری ساخته شود یا عنوانش عوض شود.
func TestResolveHierarchy_DoesNotDuplicateExistingGroup(t *testing.T) {
	in := []AutoAccountInput{
		{Code: "1", Title: "گروه دارایی سفارشی"},
		{Code: "11", Title: "کل"},
	}
	rows := resolveHierarchy(in, true)
	count := 0
	for _, r := range rows {
		if r.FullCode == "1" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("گروهِ «1» نباید تکراری شود، تعداد=%d", count)
	}
	if indexByCode(rows)["1"].Title != "گروه دارایی سفارشی" {
		t.Errorf("عنوانِ گروهِ موجود نباید بازنویسی شود")
	}
}

func indexByCode(rows []SepidarAccountRow) map[string]SepidarAccountRow {
	m := make(map[string]SepidarAccountRow, len(rows))
	for _, r := range rows {
		m[r.FullCode] = r
	}
	return m
}
