package invoicing

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestCalculate(t *testing.T) {
	lines := []CalcLine{
		{Goods: true, Quantity: d("10"), UnitPrice: d("100000"), DiscountMode: DiscountByPercent, DiscountPercent: d("10"), VATRate: d("10")},  // ناخالص ۱٬۰۰۰٬۰۰۰ − ۱۰۰٬۰۰۰
		{Goods: false, Quantity: d("2"), UnitPrice: d("250000"), DiscountMode: DiscountByAmount, DiscountAmount: d("50000"), VATRate: d("10")}, // ۵۰۰٬۰۰۰ − ۵۰٬۰۰۰
	}
	charges := []CalcCharge{
		{Kind: Addition, CalcType: Fixed, Amount: d("90000")},   // حمل
		{Kind: Addition, CalcType: Percentage, Percent: d("2")}, // ۲٪ × ۱٬۳۵۰٬۰۰۰ = ۲۷٬۰۰۰
		{Kind: Deduction, CalcType: Fixed, Amount: d("27000")},  // کسورات
	}
	tt, err := Calculate(lines, charges, true)
	if err != nil {
		t.Fatal(err)
	}
	eq := func(name string, got decimal.Decimal, want string) {
		t.Helper()
		if !got.Equal(d(want)) {
			t.Errorf("%s = %s، انتظار %s", name, got, want)
		}
	}
	eq("ناخالص", tt.Gross, "1500000")
	eq("تخفیف", tt.Discount, "150000")
	eq("خالص ردیف‌ها", tt.LinesNet, "1350000")
	eq("درصد تخفیف از مبلغ", tt.Lines[1].DiscountPercent, "10")
	eq("اضافات", tt.Additions, "117000")
	eq("کسورات", tt.Deductions, "27000")
	// سهم (اضافات − کسورات = ۹۰٬۰۰۰) به نسبت خالص: ۹۰۰٬۰۰۰ ← ۶۰٬۰۰۰ و ۴۵۰٬۰۰۰ ← ۳۰٬۰۰۰
	eq("سهم ردیف ۱", tt.Lines[0].Allocated, "60000")
	eq("سهم ردیف ۲", tt.Lines[1].Allocated, "30000")
	eq("مالیات", tt.VAT, "144000") // ۱۰٪ × ۱٬۴۴۰٬۰۰۰
	eq("مبلغ نهایی", tt.Final, "1584000")
	eq("کالا برای سند", tt.GoodsAmount, "960000")
	eq("خدمات برای سند", tt.ServicesAmount, "480000")
	if !tt.GoodsAmount.Add(tt.ServicesAmount).Add(tt.VAT).Equal(tt.Final) {
		t.Error("سند باید تراز باشد: کالا + خدمات + مالیات = مبلغ نهایی")
	}
	eq("بهای واحد رسید", tt.Lines[0].UnitCost(d("10")), "96000")

	if off, _ := Calculate(lines, charges, false); !off.VAT.IsZero() {
		t.Error("مالیات خاموش ← صفر")
	}
	for name, c := range map[string]struct {
		l []CalcLine
		c []CalcCharge
	}{
		"تخفیف بیشتر از ناخالص": {[]CalcLine{{Quantity: d("1"), UnitPrice: d("100"), DiscountMode: DiscountByAmount, DiscountAmount: d("101")}}, nil},
		"درصد تخفیف بیش از ۱۰۰": {[]CalcLine{{Quantity: d("1"), UnitPrice: d("100"), DiscountMode: DiscountByPercent, DiscountPercent: d("101")}}, nil},
		"کسورات بیش از جمع":     {[]CalcLine{{Quantity: d("1"), UnitPrice: d("100")}}, []CalcCharge{{Kind: Deduction, CalcType: Fixed, Amount: d("101")}}},
		"اضافه‌ی بی‌مبلغ":       {[]CalcLine{{Quantity: d("1"), UnitPrice: d("100")}}, []CalcCharge{{Kind: Addition, CalcType: Fixed}}},
	} {
		if _, err := Calculate(c.l, c.c, false); err == nil {
			t.Errorf("%s باید رد شود", name)
		}
	}
}
