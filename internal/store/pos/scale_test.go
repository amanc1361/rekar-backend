package pos

import "testing"

// قالب‌های رایج بارکد ترازو: پیشوند ۲ رقمی + کد ۵ رقمی + وزن ۵ رقمی (گرم) + رقم کنترل
func TestParseScale(t *testing.T) {
	c := &ScaleSettings{Enabled: true, Prefixes: "21,22", CodeLength: 5, ValueKind: "weight", ValueLength: 5}
	plu, v, ok := parseScale("2100123012504", c) // کالا 00123، وزن 01250 گرم
	if !ok || plu != "00123" || v.String() != "1250" {
		t.Fatalf("بارکد وزنی: %v %s %s", ok, plu, v)
	}
	if _, _, ok := parseScale("6261234567890", c); ok {
		t.Fatal("بارکد معمولی نباید بارکد ترازو تشخیص داده شود")
	}
	if _, _, ok := parseScale("21001230125", c); ok {
		t.Fatal("طول ناقص نباید پذیرفته شود")
	}
	c.Enabled = false
	if _, _, ok := parseScale("2100123012504", c); ok {
		t.Fatal("ترازوی غیرفعال")
	}
	c = &ScaleSettings{Enabled: true, Prefixes: "2", CodeLength: 6, ValueKind: "price", ValueLength: 5}
	if plu, v, ok := parseScale("2001234560008", c); !ok || plu != "001234" || v.String() != "56000" {
		t.Fatalf("پیشوند ۱ رقمی و کد ۶ رقمی: %v %s %s", ok, plu, v)
	}
}
