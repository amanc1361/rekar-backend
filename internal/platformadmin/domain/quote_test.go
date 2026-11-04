package domain

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(v int64) decimal.Decimal { return decimal.NewFromInt(v) }

func catalog() []*ModulePrice {
	return []*ModulePrice{
		{ModuleCode: "ACC", ModuleName: "حسابداری", MonthlyPrice: d(150000), IsCore: true, IsPurchasable: true},
		{ModuleCode: "TRE", ModuleName: "خزانه", MonthlyPrice: d(80000), IsCore: true, IsPurchasable: true},
		{ModuleCode: "INV", ModuleName: "انبار", MonthlyPrice: d(200000), IsPurchasable: true, Requires: []string{"ACC"}},
		{ModuleCode: "SAL", ModuleName: "خرید و فروش", MonthlyPrice: d(250000), IsPurchasable: true, Requires: []string{"ACC", "INV"}},
		{ModuleCode: "STO", ModuleName: "فروشگاه و صندوق", MonthlyPrice: d(300000), IsPurchasable: true, Requires: []string{"SAL"}},
	}
}

func TestDependencyResolution(t *testing.T) {
	// مشتری فقط «فروشگاه و صندوق» را انتخاب می‌کند
	resolved, auto := ResolveDependencies([]string{"STO"}, catalog())
	want := map[string]bool{"ACC": true, "TRE": true, "INV": true, "SAL": true, "STO": true}
	if len(resolved) != len(want) {
		t.Fatalf("انتظار %d ماژول، دریافت %d: %v", len(want), len(resolved), resolved)
	}
	for _, c := range resolved {
		if !want[c] {
			t.Errorf("ماژول غیرمنتظره: %s", c)
		}
	}
	// STO انتخاب کاربر بود، بقیه خودکار
	if auto["STO"] {
		t.Error("STO نباید خودکار علامت بخورد")
	}
	for _, c := range []string{"ACC", "TRE", "INV", "SAL"} {
		if !auto[c] {
			t.Errorf("%s باید خودکار اضافه شده باشد", c)
		}
	}
}

func TestQuoteMonthlyVsAnnual(t *testing.T) {
	cat := catalog()
	monthly := &BillingPeriod{Code: "monthly", Months: 1, PriceFactor: decimal.NewFromFloat(1)}
	annual := &BillingPeriod{Code: "annual", Months: 12, PriceFactor: decimal.NewFromFloat(10.2)}

	qm := BuildQuote(QuoteRequest{ModuleCodes: []string{"INV"}, PeriodCode: "monthly"}, cat, monthly, nil)
	// ACC + TRE (هسته) + INV = 150+80+200 = 430 هزار
	if !qm.Subtotal.Equal(d(430000)) {
		t.Errorf("ماهانه: انتظار 430000، دریافت %s", qm.Subtotal)
	}

	qa := BuildQuote(QuoteRequest{ModuleCodes: []string{"INV"}, PeriodCode: "annual"}, cat, annual, nil)
	// 430000 × 10.2 = 4,386,000
	if !qa.Subtotal.Equal(d(4386000)) {
		t.Errorf("سالانه: انتظار 4386000، دریافت %s", qa.Subtotal)
	}
	// معادل ماهانه باید کمتر از قیمت ماهانه باشد (تخفیف)
	if !qa.MonthlyEquivalent.LessThan(qm.Subtotal) {
		t.Errorf("معادل ماهانه‌ی سالانه (%s) باید کمتر از ماهانه (%s) باشد", qa.MonthlyEquivalent, qm.Subtotal)
	}
	if !qa.DiscountPercent.Equal(d(15)) {
		t.Errorf("تخفیف سالانه: انتظار 15، دریافت %s", qa.DiscountPercent)
	}
}

func TestModuleDiscount(t *testing.T) {
	cat := []*ModulePrice{{ModuleCode: "ACC", ModuleName: "حسابداری", MonthlyPrice: d(100000), DiscountPercent: d(20), IsPurchasable: true}}
	annual := &BillingPeriod{Code: "annual", Name: "سالانه", Months: 12, PriceFactor: d(10)}
	q := BuildQuote(QuoteRequest{ModuleCodes: []string{"ACC"}, PeriodCode: "annual"}, cat, annual, nil)
	// ۱۰۰٬۰۰۰ × ۱۰ (ضریب سالانه) × ۸۰٪ = ۸۰۰٬۰۰۰
	if !q.Total.Equal(d(800000)) || !q.Lines[0].ModuleDiscount.Equal(d(20)) {
		t.Fatalf("تخفیف ماژول: جمع %s، تخفیف خط %s", q.Total, q.Lines[0].ModuleDiscount)
	}
}

func TestBuildQuote_AppliesVATAfterDiscounts(t *testing.T) {
	cat := []*ModulePrice{{ModuleCode: "ACC", ModuleName: "حسابداری", MonthlyPrice: d(1001), IsCore: true, IsPurchasable: true}}
	period := &BillingPeriod{Code: "monthly", Months: 1, PriceFactor: d(1)}
	q := BuildQuote(QuoteRequest{PeriodCode: "monthly"}, cat, period, &BillingSettings{VATEnabled: true, VATRatePercent: d(10)})
	if !q.Subtotal.Equal(d(1001)) || !q.VATAmount.Equal(d(100)) || !q.Total.Equal(d(1101)) {
		t.Fatalf("مالیات اشتباه: پایه=%s مالیات=%s نهایی=%s", q.Subtotal, q.VATAmount, q.Total)
	}
	disabled := BuildQuote(QuoteRequest{PeriodCode: "monthly"}, cat, period, &BillingSettings{VATEnabled: false, VATRatePercent: d(10)})
	if !disabled.VATAmount.IsZero() || !disabled.Total.Equal(disabled.Subtotal) {
		t.Fatalf("مالیات غیرفعال مبلغ را تغییر داد: %+v", disabled)
	}
}
