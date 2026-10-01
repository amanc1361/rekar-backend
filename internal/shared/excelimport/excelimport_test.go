package excelimport

import (
	"bytes"
	"testing"
	"time"
)

func TestJalali(t *testing.T) {
	for _, c := range []struct {
		j    string
		want string
	}{
		{"1403/01/01", "2024-03-20"}, {"1404/01/01", "2025-03-21"}, {"1405/01/01", "2026-03-21"},
		{"1403/12/30", "2025-03-20"}, // ۱۴۰۳ کبیسه
		{"1399/12/30", "2021-03-20"}, // ۱۳۹۹ کبیسه
		{"1405/06/31", "2026-09-22"}, {"1405/07/01", "2026-09-23"}, {"۱۴۰۵/۰۷/۱۰", "2026-10-02"},
		{"2026-04-04", "2026-04-04"}, {"46000", "2025-12-09"},
	} {
		got, err := ParseDate(c.j)
		if err != nil || got.Format("2006-01-02") != c.want {
			t.Errorf("%s ← %s (%v)، انتظار %s", c.j, got.Format("2006-01-02"), err, c.want)
		}
	}
	for _, bad := range []string{"1405/07/31", "1405/13/01", "2026-02-30", "abc"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("تاریخ نامعتبر پذیرفته شد: %s", bad)
		}
	}
}

func TestNormalizeAndAutoMap(t *testing.T) {
	if Normalize("كد  حساب\u200cها ۱۲") != "کد حساب ها 12" {
		t.Errorf("یکسان‌سازی: %q", Normalize("كد  حساب\u200cها ۱۲"))
	}
	spec := Spec{Fields: []Field{{Key: "code", Title: "کد حساب", Required: true}, {Key: "name", Title: "نام", Aliases: []string{"عنوان"}}, {Key: "x", Title: "ستون نبود"}}}
	m := AutoMap(spec, []string{"عنوان", "كد  حساب", "دیگر"})
	if m["code"] != 1 || m["name"] != 0 || len(m) != 2 {
		t.Errorf("نگاشت خودکار: %v", m)
	}
	if err := CheckMapping(spec, Mapping{"name": 0}, []string{"a"}); err == nil {
		t.Error("ستون الزامی نگاشت‌نشده باید رد شود")
	}
}

func TestRowValues(t *testing.T) {
	sh := &Sheet{Headers: []string{"a", "b", "c"}, Rows: [][]string{{"۱٬۲۵۰٬۰۰۰", "(500)", "بله"}, {"", "x", "شاید"}}}
	rows := Rows(sh, Mapping{"a": 0, "b": 1, "c": 2})
	a, ok, err := rows[0].Decimal("a")
	b, _, _ := rows[0].Decimal("b")
	if !ok || err != nil || a.String() != "1250000" || b.String() != "-500" {
		t.Errorf("عدد: %s %s %v", a, b, err)
	}
	if _, ok, _ := rows[1].Decimal("a"); ok {
		t.Error("خالی ← ok=false")
	}
	if _, _, err := rows[1].Decimal("b"); err == nil {
		t.Error("عدد نامعتبر باید خطا بدهد")
	}
	if v, err := rows[0].Bool("c", false); !v || err != nil {
		t.Error("بله ← true")
	}
	if _, err := rows[1].Bool("c", false); err == nil {
		t.Error("مقدار بله/خیر نامعتبر")
	}
	if rows[0].No != 2 || rows[1].No != 3 {
		t.Error("شماره‌ی ردیف اکسل (با سرستون)")
	}
}

func TestTemplateRoundTrip(t *testing.T) {
	spec := Spec{Title: "آزمون", Fields: []Field{{Key: "code", Title: "کد", Required: true, Example: "101"}, {Key: "name", Title: "نام", Example: "صندوق"}}}
	b, err := Template(spec)
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := Read(bytes.NewReader(b))
	if err != nil || len(sheets) != 2 || sheets[0].Headers[0] != "کد" || len(sheets[0].Rows) != 1 || sheets[0].Rows[0][0] != "101" {
		t.Errorf("فایل نمونه باید با Read خوانا باشد: %v %+v", err, sheets)
	}
	if m := AutoMap(spec, sheets[0].Headers); len(m) != 2 {
		t.Errorf("نگاشت خودکار روی فایل نمونه: %v", m)
	}
	_ = time.Now
}
