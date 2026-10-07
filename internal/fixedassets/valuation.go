package fixedassets

// موتور ارزش‌گذاری و استهلاک (محض، بدون پایگاه داده) — مالکیت محاسبه با این ماژول است.
//
// استهلاک روزشمار و «بر مبنای باقی‌مانده»: مبلغ هر بازه = (ارزش دفتری − ارزش اسقاط) × روزهای بازه ÷ روزهای باقی‌مانده‌ی عمر.
//   • دوره‌ی اول ناقص و هر بازه‌ی دلخواه (ماه شمسی، سال مالی، بازه) درست حساب می‌شود؛
//   • مخارج سرمایه‌ای، تجدید ارزیابی، کاهش ارزش و تغییر عمر/اسقاط روی عمر باقی‌مانده پخش می‌شوند (محاسبه‌ی دوباره‌ی
//     آینده‌نگر) و دوره‌های ثبت‌شده دست نمی‌خورند؛
//   • بازه‌ای که به پایان عمر می‌رسد کل باقی‌مانده را می‌گیرد، پس اختلاف گرد کردن در آخرین دوره جذب می‌شود و ارزش دفتری
//     هرگز از ارزش اسقاط کمتر نمی‌شود.
// نزولی: نرخ سالانه روی ارزش دفتری ابتدای بازه، روزشمار؛ در پایان عمر تا ارزش اسقاط.
// گرد کردن: ریال صحیح (decimal؛ بدون اعشار شناور).

import (
	"time"

	"github.com/shopspring/decimal"
)

// DepreciationInput — وضعیت دارایی در آغاز محاسبه
type DepreciationInput struct {
	Method           Method
	DecliningRate    decimal.Decimal // درصد سالانه
	UsefulLifeMonths int
	StartDate        time.Time  // آغاز استهلاک (تاریخ بهره‌برداری یا افتتاحیه)
	Through          *time.Time // آخرین روز استهلاک ثبت‌شده
	Cost             decimal.Decimal
	AccumulatedDep   decimal.Decimal
	Impairment       decimal.Decimal
	Salvage          decimal.Decimal
}

// DepreciationResult — نتیجه‌ی یک بازه
type DepreciationResult struct {
	From, To         time.Time
	OpeningBook      decimal.Decimal
	Amount           decimal.Decimal
	AccumulatedAfter decimal.Decimal
	ClosingBook      decimal.Decimal
	ReachesEndOfLife bool
	FullyDepreciated bool
}

// LifeEnd — آخرین روز عمر مفید
func LifeEnd(start time.Time, months int) time.Time {
	return dateOnly(start).AddDate(0, months, 0).AddDate(0, 0, -1)
}

func days(from, to time.Time) int64 {
	return int64(dateOnly(to).Sub(dateOnly(from)).Hours()/24) + 1
}

// Depreciate — استهلاک بازه‌ی [periodFrom, periodTo]؛ ok=false یعنی چیزی برای استهلاک نیست
func Depreciate(in DepreciationInput, periodFrom, periodTo time.Time) (DepreciationResult, bool) {
	r := DepreciationResult{}
	if in.Method == MethodNone || in.UsefulLifeMonths <= 0 {
		return r, false
	}
	from := dateOnly(periodFrom)
	if s := dateOnly(in.StartDate); s.After(from) {
		from = s
	}
	if in.Through != nil {
		if next := dateOnly(*in.Through).AddDate(0, 0, 1); next.After(from) {
			from = next
		}
	}
	end := LifeEnd(in.StartDate, in.UsefulLifeMonths)
	to := dateOnly(periodTo)
	nbv := NetBook(in.Cost, in.AccumulatedDep, in.Impairment)
	remaining := nbv.Sub(in.Salvage)
	if from.After(to) || !remaining.IsPositive() {
		return r, false
	}
	r.ReachesEndOfLife = !to.Before(end)
	if r.ReachesEndOfLife {
		to = end
	}
	if from.After(to) { // عمر پیش‌تر به پایان رسیده ولی باقی‌مانده دارد (مثلاً مخارج پس از پایان عمر): کل باقی‌مانده
		from, to = dateOnly(periodFrom), dateOnly(periodFrom)
		r.ReachesEndOfLife = true
	}
	var amount decimal.Decimal
	switch {
	case r.ReachesEndOfLife:
		amount = remaining
	case in.Method == MethodDecliningBalance:
		amount = nbv.Mul(in.DecliningRate).Div(decimal.NewFromInt(100)).Mul(decimal.NewFromInt(days(from, to))).Div(decimal.NewFromInt(365)).Round(0)
	default: // خط مستقیم بر مبنای باقی‌مانده
		amount = remaining.Mul(decimal.NewFromInt(days(from, to))).Div(decimal.NewFromInt(days(from, end))).Round(0)
	}
	if amount.GreaterThan(remaining) {
		amount = remaining
	}
	if !amount.IsPositive() {
		return r, false
	}
	r.From, r.To = from, to
	r.OpeningBook = nbv
	r.Amount = amount
	r.AccumulatedAfter = in.AccumulatedDep.Add(amount)
	r.ClosingBook = nbv.Sub(amount)
	r.FullyDepreciated = !r.ClosingBook.Sub(in.Salvage).IsPositive()
	return r, true
}

// GainLoss — سود (مثبت) یا زیان (منفی) واگذاری: مبلغ واگذاری − ارزش دفتری
func GainLoss(proceeds, cost, accDep, impairment decimal.Decimal) decimal.Decimal {
	return proceeds.Sub(NetBook(cost, accDep, impairment))
}
