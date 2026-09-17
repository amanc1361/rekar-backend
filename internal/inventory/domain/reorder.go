package domain

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── پیشنهاد سفارش خرید ────────────────────────────────────────────
//
// به‌جای اینکه فروشگاه‌دار هر روز لیست کمبود را چشمی چک کند، سیستم از روی
// سرعت فروش واقعی می‌گوید چه چیزی و چقدر باید سفارش داد.

type ReorderFilter struct {
	WarehouseID *uuid.UUID
	// LookbackDays — بازه‌ی محاسبه‌ی سرعت فروش (پیش‌فرض ۳۰)
	LookbackDays int
	// CoverageDays — افق پوشش: موجودی باید چند روز کفاف بدهد (پیش‌فرض ۱۴)
	CoverageDays int
}

type ReorderRow struct {
	ProductID    uuid.UUID
	ProductCode  string
	ProductName  string
	BaseUnit     string
	OnHand       decimal.Decimal // موجودی فعلی
	SoldQty      decimal.Decimal // فروش در بازه
	DailyRate    decimal.Decimal // سرعت فروش روزانه
	ReorderPoint decimal.Decimal
	MinLevel     decimal.Decimal
	SupplierID   *uuid.UUID
	SupplierName string
	LastPrice    decimal.Decimal

	// محاسبه‌شده
	DaysLeft        decimal.Decimal // موجودی چند روز دیگر تمام می‌شود
	SuggestedQty    decimal.Decimal // مقدار پیشنهادی سفارش
	EstimatedAmount decimal.Decimal // مبلغ تقریبی بر اساس آخرین قیمت خرید
	Urgency         string          // critical | warning | normal
}

// ComputeSuggestion — روز باقی‌مانده، مقدار پیشنهادی و فوریت
func (r *ReorderRow) ComputeSuggestion(coverageDays int) {
	horizon := decimal.NewFromInt(int64(coverageDays))

	if r.DailyRate.IsPositive() {
		r.DaysLeft = r.OnHand.Div(r.DailyRate).Round(1)
		// نیاز افق پوشش منهای موجودی
		need := r.DailyRate.Mul(horizon).Sub(r.OnHand)
		if need.IsPositive() {
			r.SuggestedQty = need.Ceil()
		}
	} else {
		// بدون فروش اخیر — فقط بر اساس نقطه‌ی سفارش
		r.DaysLeft = decimal.NewFromInt(9999)
	}

	// حداقل تا نقطه‌ی سفارش (یا حداقل موجودی) پر شود
	target := r.ReorderPoint
	if r.MinLevel.GreaterThan(target) {
		target = r.MinLevel
	}
	if gap := target.Sub(r.OnHand); gap.GreaterThan(r.SuggestedQty) {
		r.SuggestedQty = gap.Ceil()
	}
	if r.SuggestedQty.IsNegative() {
		r.SuggestedQty = decimal.Zero
	}

	r.EstimatedAmount = r.SuggestedQty.Mul(r.LastPrice)

	switch {
	case r.OnHand.LessThanOrEqual(decimal.Zero):
		r.Urgency = "critical" // تمام شده
	case r.DailyRate.IsPositive() && r.DaysLeft.LessThanOrEqual(decimal.NewFromInt(7)):
		r.Urgency = "critical" // کمتر از یک هفته
	case r.ReorderPoint.IsPositive() && r.OnHand.LessThanOrEqual(r.ReorderPoint):
		r.Urgency = "warning"
	default:
		r.Urgency = "normal"
	}
}

type ReorderRepository interface {
	Suggestions(ctx context.Context, tenantID uuid.UUID, f ReorderFilter) ([]*ReorderRow, error)
}
