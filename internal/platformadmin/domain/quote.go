package domain

import (
	"github.com/shopspring/decimal"
)

// ── موتور محاسبه‌ی قیمت ───────────────────────────────────────────
//
// کار اصلی اینجاست: گرفتن سبد انتخابی مشتری، افزودن خودکار پیش‌نیازها،
// و محاسبه‌ی قیمت بر اساس دوره. هیچ وابستگی به دیتابیس ندارد تا
// تست‌پذیر بماند و همان منطق در UI هم قابل تکرار باشد.

// ResolveDependencies — پیش‌نیازهای هر ماژول را به‌صورت بازگشتی اضافه می‌کند.
//
// چرا خودکار و نه خطا: اگر مشتری «فروشگاه و صندوق» را انتخاب کند و ما
// بگوییم «اول باید فروش بخری»، فروش را می‌کُشیم. به‌جایش پیش‌نیاز را با
// قیمتش به سبد اضافه می‌کنیم و شفاف نشان می‌دهیم چرا آنجاست.
//
// ماژول‌های هسته همیشه اضافه می‌شوند چون بدون آن‌ها هیچ‌چیز کار نمی‌کند.
func ResolveDependencies(selected []string, catalog []*ModulePrice) (resolved []string, autoAdded map[string]bool) {
	byCode := make(map[string]*ModulePrice, len(catalog))
	for _, m := range catalog {
		byCode[m.ModuleCode] = m
	}

	inCart := make(map[string]bool, len(selected))
	autoAdded = make(map[string]bool)

	// هسته‌ها همیشه
	for _, m := range catalog {
		if m.IsCore && m.IsPurchasable {
			if !contains(selected, m.ModuleCode) {
				autoAdded[m.ModuleCode] = true
			}
			inCart[m.ModuleCode] = true
		}
	}
	for _, c := range selected {
		if _, ok := byCode[c]; ok {
			inCart[c] = true
		}
	}

	// بستن بازگشتی وابستگی‌ها. سقف تکرار برای ایمنی در برابر حلقه‌ی
	// احتمالی در داده (که CHECK دیتابیس هم جلویش را می‌گیرد).
	for i := 0; i < len(catalog)+1; i++ {
		changed := false
		for code := range inCart {
			m := byCode[code]
			if m == nil {
				continue
			}
			for _, req := range m.Requires {
				if !inCart[req] {
					inCart[req] = true
					autoAdded[req] = true
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	// خروجی به ترتیب کاتالوگ تا نمایش پایدار باشد
	for _, m := range catalog {
		if inCart[m.ModuleCode] {
			resolved = append(resolved, m.ModuleCode)
		}
	}
	return resolved, autoAdded
}

// BuildQuote — محاسبه‌ی نهایی قیمت سبد.
//
// هر خط: قیمت ماهانه × ضریب دوره (ضریب کمتر از تعداد ماه = تخفیف پیش‌پرداخت) × (۱ − تخفیف ماژول٪).
func BuildQuote(req QuoteRequest, catalog []*ModulePrice, period *BillingPeriod, settings *BillingSettings) Quote {
	resolved, autoAdded := ResolveDependencies(req.ModuleCodes, catalog)
	byCode := make(map[string]*ModulePrice, len(catalog))
	for _, m := range catalog {
		byCode[m.ModuleCode] = m
	}

	q := Quote{}
	factor := decimal.NewFromInt(1)
	if period != nil {
		q.PeriodCode = period.Code
		q.PeriodName = period.Name
		q.Months = period.Months
		q.DiscountPercent = period.DiscountPercent()
		factor = period.PriceFactor
	}
	hundred := decimal.NewFromInt(100)
	for _, code := range resolved {
		m := byCode[code]
		if m == nil || !m.IsPurchasable {
			continue
		}
		line := QuoteLine{
			ModuleCode: m.ModuleCode, ModuleName: m.ModuleName, IsCore: m.IsCore, AutoAdded: autoAdded[m.ModuleCode],
			UnitPrice: m.MonthlyPrice, ModuleDiscount: m.DiscountPercent,
		}
		total := m.MonthlyPrice.Mul(factor)
		if m.DiscountPercent.IsPositive() {
			total = total.Mul(hundred.Sub(m.DiscountPercent)).Div(hundred)
		}
		line.LineTotal = total.Round(0)
		q.Lines = append(q.Lines, line)
		q.Subtotal = q.Subtotal.Add(line.LineTotal)
	}
	q.Total = q.Subtotal
	if settings != nil {
		q.VATEnabled = settings.VATEnabled
		q.VATRatePercent = settings.VATRatePercent
		if settings.VATEnabled && settings.VATRatePercent.IsPositive() {
			q.VATAmount = q.Subtotal.Mul(settings.VATRatePercent).Div(hundred).Round(0)
			q.Total = q.Subtotal.Add(q.VATAmount)
		}
	}
	// معادل ماهانه — برای مقایسه‌ی دوره‌ها در UI («ماهی X تومان»)
	if q.Months > 0 {
		q.MonthlyEquivalent = q.Total.Div(decimal.NewFromInt(int64(q.Months))).Round(0)
	}
	return q
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
