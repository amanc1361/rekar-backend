// Package depreciation — موتور محاسبه استهلاک
//
// ۳ روش استهلاک پشتیبانی می‌شود:
//
//   ۱) خطی (Straight Line):
//      maxDep = (cost - salvage) / useful_life_months
//      عدد ثابت ماهانه — تا زمانی که accumulated < (cost - salvage) برسد
//
//   ۲) نزولی (Declining Balance):
//      maxDep = book_value × annual_rate / 12
//      هر ماه روی مانده دفتری اعمال می‌شود — مانده هرگز کمتر از salvage نمی‌شود
//
//   ۳) تولید (Units of Production):
//      maxDep = (cost - salvage) × (units_this_period / total_units)
//      نیاز به ورودی units_this_period دارد
//
// قواعد عمومی:
//   • cap نهایی: depreciation هرگز باعث نمی‌شود accumulated > (cost - salvage) باشد
//   • اگر دارایی fully depreciated باشد، 0 برمی‌گرداند
//   • اگر روش units است و units_this_period داده نشده، 0 برمی‌گرداند
//   • تاریخ بهره‌برداری بعد از پایان دوره → 0 (هنوز شروع نشده)
package depreciation

import (
	"time"

	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
)

// Input — ورودی محاسبه استهلاک یک دارایی برای یک دوره
type Input struct {
	Asset           *domain.Asset
	PeriodEndDate   time.Time
	UnitsThisPeriod decimal.Decimal // فقط برای units_of_production
}

// Result — نتیجه محاسبه
type Result struct {
	OpeningBookValue   decimal.Decimal
	DepreciationAmount decimal.Decimal
	ClosingBookValue   decimal.Decimal
	MethodUsed         domain.DepreciationMethod
	Skipped            bool
	SkipReason         string
}

// Calculate — محاسبه استهلاک یک دارایی برای یک دوره
func Calculate(in Input) Result {
	a := in.Asset
	opening := a.BookValue()
	result := Result{
		OpeningBookValue: opening,
		MethodUsed:       a.DepreciationMethod,
		ClosingBookValue: opening,
	}

	// اگر دارایی هنوز بهره‌برداری نشده
	if in.PeriodEndDate.Before(a.InServiceDate) {
		result.Skipped = true
		result.SkipReason = "هنوز بهره‌برداری نشده"
		return result
	}

	// اگر کاملاً مستهلک
	if a.IsFullyDepreciated() {
		result.Skipped = true
		result.SkipReason = "کاملاً مستهلک شده"
		return result
	}

	// اگر واگذار شده
	if a.Status == domain.AssetDisposed || a.Status == domain.AssetWrittenOff {
		result.Skipped = true
		result.SkipReason = "واگذار/معدوم شده"
		return result
	}

	depreciableBase := a.DepreciableBase() // cost - salvage
	remainingDepreciable := depreciableBase.Sub(a.AccumulatedDepreciation)

	if remainingDepreciable.IsNegative() || remainingDepreciable.IsZero() {
		result.Skipped = true
		result.SkipReason = "بدون استهلاک باقی‌مانده"
		return result
	}

	var amount decimal.Decimal

	switch a.DepreciationMethod {
	case domain.MethodStraightLine:
		amount = straightLine(a, depreciableBase)
	case domain.MethodDeclining:
		amount = declining(a, opening)
	case domain.MethodUnitsOfProduction:
		amount = unitsOfProduction(a, depreciableBase, in.UnitsThisPeriod)
		if amount.IsZero() && in.UnitsThisPeriod.IsZero() {
			result.Skipped = true
			result.SkipReason = "تولید این دوره صفر است"
			return result
		}
	default:
		amount = straightLine(a, depreciableBase)
	}

	// cap: استهلاک نباید بیش از مانده مستهلک‌شدنی باشد
	if amount.GreaterThan(remainingDepreciable) {
		amount = remainingDepreciable
	}
	// نباید منفی شود
	if amount.IsNegative() {
		amount = decimal.Zero
	}

	result.DepreciationAmount = amount.Round(0) // گرد به ریال
	result.ClosingBookValue = opening.Sub(result.DepreciationAmount)
	return result
}

// straightLine — (cost - salvage) / useful_life_months
func straightLine(a *domain.Asset, depreciableBase decimal.Decimal) decimal.Decimal {
	if a.UsefulLifeMonths <= 0 {
		return decimal.Zero
	}
	return depreciableBase.Div(decimal.NewFromInt(int64(a.UsefulLifeMonths)))
}

// declining — book_value × annual_rate / 12
func declining(a *domain.Asset, bookValue decimal.Decimal) decimal.Decimal {
	if a.DecliningRate.IsZero() || a.DecliningRate.IsNegative() {
		return decimal.Zero
	}
	monthlyRate := a.DecliningRate.Div(decimal.NewFromInt(12))
	return bookValue.Mul(monthlyRate)
}

// unitsOfProduction — (cost - salvage) × (units_this_period / total_units)
func unitsOfProduction(a *domain.Asset, depreciableBase, unitsThisPeriod decimal.Decimal) decimal.Decimal {
	if a.TotalUnits.IsZero() || a.TotalUnits.IsNegative() {
		return decimal.Zero
	}
	if unitsThisPeriod.IsZero() || unitsThisPeriod.IsNegative() {
		return decimal.Zero
	}
	return depreciableBase.Mul(unitsThisPeriod).Div(a.TotalUnits)
}

// EstimateAnnualForecast — تخمین استهلاک یک سال آینده (برای schedule report)
//
// ساده: استهلاک ماهانه × ۱۲ (برای straight_line) یا
//       جمع استهلاک تا ۱۲ ماه با کاهش مانده (برای declining)
func EstimateAnnualForecast(a *domain.Asset, months int) []MonthlyForecast {
	out := make([]MonthlyForecast, 0, months)
	currentBook := a.BookValue()
	depreciableBase := a.DepreciableBase()
	totalDepreciated := a.AccumulatedDepreciation

	for m := 1; m <= months; m++ {
		remaining := depreciableBase.Sub(totalDepreciated)
		if remaining.IsZero() || remaining.IsNegative() {
			break
		}
		var amount decimal.Decimal
		switch a.DepreciationMethod {
		case domain.MethodStraightLine:
			amount = straightLine(a, depreciableBase)
		case domain.MethodDeclining:
			amount = declining(a, currentBook)
		default:
			amount = straightLine(a, depreciableBase)
		}
		if amount.GreaterThan(remaining) {
			amount = remaining
		}
		amount = amount.Round(0)
		currentBook = currentBook.Sub(amount)
		totalDepreciated = totalDepreciated.Add(amount)
		out = append(out, MonthlyForecast{
			MonthOffset:    m,
			DepAmount:      amount,
			AccumulatedDep: totalDepreciated,
			BookValue:      currentBook,
		})
	}
	return out
}

type MonthlyForecast struct {
	MonthOffset    int             // 1 = ماه آینده
	DepAmount      decimal.Decimal
	AccumulatedDep decimal.Decimal
	BookValue      decimal.Decimal
}
