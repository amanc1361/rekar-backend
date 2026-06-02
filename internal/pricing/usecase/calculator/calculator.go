// Package calculator — موتور محاسبه فاکتور با اعمال price list، تخفیف و کوپن
//
// ترتیب canonical محاسبات:
//
//	۱) base_unit_price       (از price list یا قیمت محصول)
//	۲) item_discount         (% یا fixed per item)
//	۳) line_total            (= (base - item_discount) × quantity)
//	۴) subtotal              (= sum of line_totals)
//	۵) doc_discount          (% یا fixed روی subtotal)
//	۶) coupon_discount       (% یا fixed، با اعمال max_discount)
//	۷) discounted_total      (= subtotal - doc_discount - coupon_discount)
//	۸) tax                   (روی discounted_total)
//	۹) final_total           (= discounted_total + tax)
package calculator

import (
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	"github.com/shopspring/decimal"
)

// ItemInput — یک قلم فاکتور قبل از محاسبه
type ItemInput struct {
	ProductID         string          // فقط برای trace
	BaseUnitPrice     decimal.Decimal // قیمت پایه (پس از price list resolve)
	Quantity          decimal.Decimal
	ItemDiscountType  domain.DiscountType // percentage | fixed | ""
	ItemDiscountValue decimal.Decimal     // مقدار (0 اگر ندارد)
	TaxRatePercent    decimal.Decimal     // مالیات per item (اگر variable است)
}

// ItemResult — یک قلم فاکتور پس از محاسبه
type ItemResult struct {
	ProductID           string
	BaseUnitPrice       decimal.Decimal // قیمت پایه
	ItemDiscountPerUnit decimal.Decimal // مبلغ تخفیف per unit
	NetUnitPrice        decimal.Decimal // = base - item_discount per unit
	Quantity            decimal.Decimal
	LineSubtotal        decimal.Decimal // = base × qty (gross)
	LineDiscount        decimal.Decimal // = item_discount_per_unit × qty
	LineNetTotal        decimal.Decimal // = net_unit × qty
	LineTaxRate         decimal.Decimal
	LineTaxAmount       decimal.Decimal // محاسبه‌شده بعد از doc discount allocation
}

// DocumentInput — ورودی محاسبه کل فاکتور
type DocumentInput struct {
	Items []ItemInput

	// تخفیف کل سند
	DocDiscountType  domain.DiscountType // percentage | fixed | ""
	DocDiscountValue decimal.Decimal

	// کوپن (در صورت اعمال)
	Coupon *domain.Coupon // nil اگر کوپن نیست

	// مالیات
	// اگر TaxRatePercent ست شده باشد، روی همه‌ی items اعمال می‌شود
	// اگر items مالیات per-item داشته باشند، این ignore می‌شود
	GlobalTaxRatePercent decimal.Decimal
}

// DocumentResult — نتیجه‌ی محاسبه
type DocumentResult struct {
	Items []ItemResult

	// totals
	GrossSubtotal     decimal.Decimal // sum of (base × qty) قبل از هر تخفیف
	ItemDiscountTotal decimal.Decimal // sum of item discounts
	Subtotal          decimal.Decimal // = gross - item_discounts (پس از item discounts)

	// document-level discounts
	DocDiscountAmount    decimal.Decimal // مبلغ تخفیف کل سند
	CouponDiscountAmount decimal.Decimal // مبلغ تخفیف کوپن

	// totals
	TotalDiscountAmount decimal.Decimal // = item_total + doc + coupon
	DiscountedTotal     decimal.Decimal // = subtotal - doc - coupon (قبل از مالیات)
	TaxAmount           decimal.Decimal
	FinalTotal          decimal.Decimal // = discounted_total + tax
}

// Calculate — محاسبه canonical فاکتور
func Calculate(input DocumentInput) DocumentResult {
	result := DocumentResult{
		Items: make([]ItemResult, 0, len(input.Items)),
	}

	// ── مرحله ۱-۴: محاسبه per item ──────────────────────────
	for _, it := range input.Items {
		itemDiscountPerUnit := computeItemDiscount(
			it.BaseUnitPrice, it.ItemDiscountType, it.ItemDiscountValue,
		)
		// تخفیف نمی‌تواند بیشتر از قیمت پایه باشد
		if itemDiscountPerUnit.GreaterThan(it.BaseUnitPrice) {
			itemDiscountPerUnit = it.BaseUnitPrice
		}
		netUnit := it.BaseUnitPrice.Sub(itemDiscountPerUnit)

		ir := ItemResult{
			ProductID:           it.ProductID,
			BaseUnitPrice:       it.BaseUnitPrice,
			ItemDiscountPerUnit: itemDiscountPerUnit,
			NetUnitPrice:        netUnit,
			Quantity:            it.Quantity,
			LineSubtotal:        it.BaseUnitPrice.Mul(it.Quantity),
			LineDiscount:        itemDiscountPerUnit.Mul(it.Quantity),
			LineNetTotal:        netUnit.Mul(it.Quantity),
			LineTaxRate:         it.TaxRatePercent,
		}
		result.Items = append(result.Items, ir)
		result.GrossSubtotal = result.GrossSubtotal.Add(ir.LineSubtotal)
		result.ItemDiscountTotal = result.ItemDiscountTotal.Add(ir.LineDiscount)
	}

	result.Subtotal = result.GrossSubtotal.Sub(result.ItemDiscountTotal)

	// ── مرحله ۵: تخفیف کل سند ──────────────────────────────
	result.DocDiscountAmount = computeDocDiscount(
		result.Subtotal, input.DocDiscountType, input.DocDiscountValue,
	)
	if result.DocDiscountAmount.GreaterThan(result.Subtotal) {
		result.DocDiscountAmount = result.Subtotal
	}

	// ── مرحله ۶: کوپن ──────────────────────────────────────
	if input.Coupon != nil {
		// کوپن روی subtotal - doc_discount اعمال می‌شود
		afterDocDiscount := result.Subtotal.Sub(result.DocDiscountAmount)
		result.CouponDiscountAmount = coupon.CalculateDiscount(input.Coupon, afterDocDiscount)
	}

	// ── مرحله ۷: مجموع تخفیف‌ها ────────────────────────────
	result.TotalDiscountAmount = result.ItemDiscountTotal.
		Add(result.DocDiscountAmount).
		Add(result.CouponDiscountAmount)

	result.DiscountedTotal = result.Subtotal.
		Sub(result.DocDiscountAmount).
		Sub(result.CouponDiscountAmount)
	if result.DiscountedTotal.IsNegative() {
		result.DiscountedTotal = decimal.Zero
	}

	// ── مرحله ۸: مالیات ─────────────────────────────────────
	// allocation تخفیف کل سند به items proportional
	// سپس مالیات per item
	hasItemTax := false
	for _, ir := range result.Items {
		if ir.LineTaxRate.IsPositive() {
			hasItemTax = true
			break
		}
	}

	if hasItemTax {
		// مالیات per item با اعمال proportional discount allocation
		totalDocLevelDiscount := result.DocDiscountAmount.Add(result.CouponDiscountAmount)
		for i := range result.Items {
			ir := &result.Items[i]
			// سهم proportional از doc-level discount
			var itemDocDiscount decimal.Decimal
			if result.Subtotal.IsPositive() {
				ratio := ir.LineNetTotal.Div(result.Subtotal)
				itemDocDiscount = totalDocLevelDiscount.Mul(ratio)
			}
			itemTaxableAmount := ir.LineNetTotal.Sub(itemDocDiscount)
			if itemTaxableAmount.IsNegative() {
				itemTaxableAmount = decimal.Zero
			}
			ir.LineTaxAmount = itemTaxableAmount.Mul(ir.LineTaxRate).Div(decimal.NewFromInt(100))
			result.TaxAmount = result.TaxAmount.Add(ir.LineTaxAmount)
		}
	} else if input.GlobalTaxRatePercent.IsPositive() {
		// مالیات روی discounted_total
		result.TaxAmount = result.DiscountedTotal.
			Mul(input.GlobalTaxRatePercent).
			Div(decimal.NewFromInt(100))
	}

	// ── مرحله ۹: جمع نهایی ──────────────────────────────────
	result.FinalTotal = result.DiscountedTotal.Add(result.TaxAmount)

	return result
}

// ── Helpers ───────────────────────────────────────────────────

func computeItemDiscount(
	basePrice decimal.Decimal,
	discountType domain.DiscountType,
	discountValue decimal.Decimal,
) decimal.Decimal {
	if !discountValue.IsPositive() {
		return decimal.Zero
	}
	switch discountType {
	case domain.DiscountPercentage:
		return basePrice.Mul(discountValue).Div(decimal.NewFromInt(100))
	case domain.DiscountFixed:
		return discountValue
	}
	return decimal.Zero
}

func computeDocDiscount(
	subtotal decimal.Decimal,
	discountType domain.DiscountType,
	discountValue decimal.Decimal,
) decimal.Decimal {
	if !discountValue.IsPositive() {
		return decimal.Zero
	}
	switch discountType {
	case domain.DiscountPercentage:
		return subtotal.Mul(discountValue).Div(decimal.NewFromInt(100))
	case domain.DiscountFixed:
		return discountValue
	}
	return decimal.Zero
}
