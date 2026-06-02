package calculator

import (
	"testing"

	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	v, _ := decimal.NewFromString(s)
	return v
}

// TestSimpleInvoice — فاکتور ساده بدون تخفیف
func TestSimpleInvoice(t *testing.T) {
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{ProductID: "p1", BaseUnitPrice: d("100"), Quantity: d("2")},
			{ProductID: "p2", BaseUnitPrice: d("50"), Quantity: d("3")},
		},
	})
	// expected: subtotal = 200 + 150 = 350
	if !result.Subtotal.Equal(d("350")) {
		t.Errorf("expected subtotal 350, got %s", result.Subtotal)
	}
	if !result.FinalTotal.Equal(d("350")) {
		t.Errorf("expected final 350, got %s", result.FinalTotal)
	}
}

// TestItemDiscount — تخفیف per item
func TestItemDiscountPercentage(t *testing.T) {
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{
				ProductID: "p1", BaseUnitPrice: d("100"), Quantity: d("2"),
				ItemDiscountType:  domain.DiscountPercentage,
				ItemDiscountValue: d("10"), // ۱۰٪
			},
		},
	})
	// expected: 100 - 10 = 90 per unit; 90 × 2 = 180
	if !result.Subtotal.Equal(d("180")) {
		t.Errorf("expected subtotal 180, got %s", result.Subtotal)
	}
	if !result.ItemDiscountTotal.Equal(d("20")) {
		t.Errorf("expected item discount total 20, got %s", result.ItemDiscountTotal)
	}
}

// TestDocDiscount — تخفیف کل سند
func TestDocDiscountFixed(t *testing.T) {
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{ProductID: "p1", BaseUnitPrice: d("100"), Quantity: d("5")},
		},
		DocDiscountType:  domain.DiscountFixed,
		DocDiscountValue: d("50"),
	})
	// expected: subtotal 500, doc discount 50, final 450
	if !result.DocDiscountAmount.Equal(d("50")) {
		t.Errorf("expected doc discount 50, got %s", result.DocDiscountAmount)
	}
	if !result.FinalTotal.Equal(d("450")) {
		t.Errorf("expected final 450, got %s", result.FinalTotal)
	}
}

// TestCoupon
func TestCouponPercentage(t *testing.T) {
	coupon := &domain.Coupon{
		DiscountType:  domain.DiscountPercentage,
		DiscountValue: d("5"), // ۵٪
	}
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{ProductID: "p1", BaseUnitPrice: d("1000"), Quantity: d("1")},
		},
		Coupon: coupon,
	})
	// expected: 1000 - 50 = 950
	if !result.CouponDiscountAmount.Equal(d("50")) {
		t.Errorf("expected coupon discount 50, got %s", result.CouponDiscountAmount)
	}
	if !result.FinalTotal.Equal(d("950")) {
		t.Errorf("expected final 950, got %s", result.FinalTotal)
	}
}

// TestCouponWithMaxLimit
func TestCouponWithMaxLimit(t *testing.T) {
	maxDisc := d("30")
	coupon := &domain.Coupon{
		DiscountType:      domain.DiscountPercentage,
		DiscountValue:     d("10"),  // ۱۰٪
		MaxDiscountAmount: &maxDisc, // ولی حداکثر ۳۰
	}
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{ProductID: "p1", BaseUnitPrice: d("500"), Quantity: d("1")},
		},
		Coupon: coupon,
	})
	// expected: 10% of 500 = 50, but capped at 30
	if !result.CouponDiscountAmount.Equal(d("30")) {
		t.Errorf("expected coupon discount 30 (capped), got %s", result.CouponDiscountAmount)
	}
}

// TestFullStack — همه با هم
func TestFullStack(t *testing.T) {
	coupon := &domain.Coupon{
		DiscountType:  domain.DiscountPercentage,
		DiscountValue: d("5"),
	}
	result := Calculate(DocumentInput{
		Items: []ItemInput{
			{
				ProductID:         "p1",
				BaseUnitPrice:     d("100"),
				Quantity:          d("10"),
				ItemDiscountType:  domain.DiscountPercentage,
				ItemDiscountValue: d("10"), // ۱۰٪ تخفیف per item
			},
		},
		DocDiscountType:      domain.DiscountFixed,
		DocDiscountValue:     d("50"),
		Coupon:               coupon,
		GlobalTaxRatePercent: d("9"), // ۹٪ مالیات
	})
	// 100 × 10 = 1000 (gross)
	// item discount 10 × 10 = 100
	// subtotal = 900
	// doc discount 50
	// after doc = 850
	// coupon 5% of 850 = 42.5
	// discounted total = 807.5
	// tax 9% of 807.5 = 72.675
	// final = 880.175
	if !result.GrossSubtotal.Equal(d("1000")) {
		t.Errorf("gross expected 1000, got %s", result.GrossSubtotal)
	}
	if !result.Subtotal.Equal(d("900")) {
		t.Errorf("subtotal expected 900, got %s", result.Subtotal)
	}
	if !result.DocDiscountAmount.Equal(d("50")) {
		t.Errorf("doc discount expected 50, got %s", result.DocDiscountAmount)
	}
	if !result.CouponDiscountAmount.Equal(d("42.5")) {
		t.Errorf("coupon expected 42.5, got %s", result.CouponDiscountAmount)
	}
	if !result.DiscountedTotal.Equal(d("807.5")) {
		t.Errorf("discounted total expected 807.5, got %s", result.DiscountedTotal)
	}
	if !result.TaxAmount.Equal(d("72.675")) {
		t.Errorf("tax expected 72.675, got %s", result.TaxAmount)
	}
	if !result.FinalTotal.Equal(d("880.175")) {
		t.Errorf("final expected 880.175, got %s", result.FinalTotal)
	}
}
