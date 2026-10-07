package fixedassets

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func d(v int64) decimal.Decimal { return decimal.NewFromInt(v) }

func day(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC) }

// خط مستقیم: ۱۲٬۰۰۰٬۰۰۰ با اسقاط ۰ و عمر ۱۲ ماه، ماه‌به‌ماه ← جمع دقیقاً ۱۲٬۰۰۰٬۰۰۰ و آخرین ماه به صفر
func TestStraightLineFullLifeAndRounding(t *testing.T) {
	in := DepreciationInput{Method: MethodStraightLine, UsefulLifeMonths: 12, StartDate: day(2026, 1, 1), Cost: d(12000000)}
	total := decimal.Zero
	for m := 1; m <= 13; m++ {
		from := day(2026, time.Month(m), 1)
		r, ok := Depreciate(in, from, from.AddDate(0, 1, -1))
		if !ok {
			if m <= 12 {
				t.Fatalf("ماه %d بدون استهلاک", m)
			}
			continue
		}
		total = total.Add(r.Amount)
		in.AccumulatedDep = r.AccumulatedAfter
		th := r.To
		in.Through = &th
		if m == 12 && (!r.ReachesEndOfLife || !r.ClosingBook.IsZero() || !r.FullyDepreciated) {
			t.Fatalf("آخرین ماه: پایان عمر %v ارزش پایانی %s", r.ReachesEndOfLife, r.ClosingBook)
		}
	}
	if !total.Equal(d(12000000)) {
		t.Fatalf("جمع استهلاک عمر: %s", total)
	}
}

// دوره‌ی اول ناقص: بهره‌برداری از ۱۶ ژانویه ← استهلاک ژانویه کمتر از یک ماه کامل
func TestPartialFirstPeriod(t *testing.T) {
	in := DepreciationInput{Method: MethodStraightLine, UsefulLifeMonths: 12, StartDate: day(2026, 1, 16), Cost: d(3650000)}
	r, ok := Depreciate(in, day(2026, 1, 1), day(2026, 1, 31))
	if !ok || !r.From.Equal(day(2026, 1, 16)) || r.Amount.GreaterThanOrEqual(d(3650000/12)) || !r.Amount.IsPositive() {
		t.Fatalf("دوره‌ی اول ناقص: از %s مبلغ %s", r.From.Format("2006-01-02"), r.Amount)
	}
}

// حفاظت ارزش اسقاط: ارزش دفتری هرگز کمتر از اسقاط نمی‌شود؛ بازه‌ی فراتر از عمر فقط تا پایان عمر
func TestSalvageProtection(t *testing.T) {
	in := DepreciationInput{Method: MethodStraightLine, UsefulLifeMonths: 24, StartDate: day(2025, 1, 1), Cost: d(10000000), Salvage: d(1000000)}
	r, ok := Depreciate(in, day(2025, 1, 1), day(2030, 12, 31))
	if !ok || !r.ClosingBook.Equal(d(1000000)) || !r.Amount.Equal(d(9000000)) || !r.To.Equal(day(2026, 12, 31)) {
		t.Fatalf("اسقاط: پایانی %s مبلغ %s تا %s", r.ClosingBook, r.Amount, r.To.Format("2006-01-02"))
	}
	in.AccumulatedDep = r.AccumulatedAfter
	th := r.To
	in.Through = &th
	if _, ok := Depreciate(in, day(2027, 1, 1), day(2027, 1, 31)); ok {
		t.Fatalf("دارایی کاملاً مستهلک نباید استهلاک بیشتری بگیرد")
	}
}

// جلوگیری از هم‌پوشانی: بازه‌ای که پیش‌تر مستهلک شده چیزی نمی‌دهد
func TestNoOverlap(t *testing.T) {
	th := day(2026, 3, 31)
	in := DepreciationInput{Method: MethodStraightLine, UsefulLifeMonths: 60, StartDate: day(2026, 1, 1), Through: &th, Cost: d(6000000), AccumulatedDep: d(300000)}
	if _, ok := Depreciate(in, day(2026, 3, 1), day(2026, 3, 31)); ok {
		t.Fatalf("بازه‌ی مستهلک‌شده دوباره محاسبه شد")
	}
	r, ok := Depreciate(in, day(2026, 3, 1), day(2026, 4, 30))
	if !ok || !r.From.Equal(day(2026, 4, 1)) {
		t.Fatalf("ادامه از روز پس از آخرین استهلاک: %s", r.From.Format("2006-01-02"))
	}
}

// مخارج سرمایه‌ای میان عمر روی عمر باقی‌مانده پخش می‌شود (آینده‌نگر)
func TestImprovementSpreadsOverRemainingLife(t *testing.T) {
	th := day(2026, 6, 30)
	in := DepreciationInput{Method: MethodStraightLine, UsefulLifeMonths: 12, StartDate: day(2026, 1, 1), Through: &th,
		Cost: d(12000000 + 600000), AccumulatedDep: d(6000000)} // نیمه‌ی عمر + مخارج ۶۰۰٬۰۰۰
	total := decimal.Zero
	for m := 7; m <= 12; m++ {
		from := day(2026, time.Month(m), 1)
		r, ok := Depreciate(in, from, from.AddDate(0, 1, -1))
		if !ok {
			t.Fatalf("ماه %d", m)
		}
		total = total.Add(r.Amount)
		in.AccumulatedDep = r.AccumulatedAfter
		x := r.To
		in.Through = &x
	}
	if !total.Equal(d(6600000)) {
		t.Fatalf("باقی‌مانده‌ی پس از مخارج: %s", total)
	}
}

// نزولی: نرخ ۲۰٪ سالانه روی ارزش دفتری؛ در پایان عمر تا اسقاط
func TestDecliningBalance(t *testing.T) {
	in := DepreciationInput{Method: MethodDecliningBalance, DecliningRate: d(20), UsefulLifeMonths: 24, StartDate: day(2025, 1, 1), Cost: d(10000000), Salvage: d(500000)}
	r, ok := Depreciate(in, day(2025, 1, 1), day(2025, 12, 31))
	if !ok || !r.Amount.Equal(d(2000000)) {
		t.Fatalf("سال اول نزولی: %s", r.Amount)
	}
	in.AccumulatedDep = r.AccumulatedAfter
	th := r.To
	in.Through = &th
	r, ok = Depreciate(in, day(2026, 1, 1), day(2026, 12, 31))
	if !ok || !r.ReachesEndOfLife || !r.ClosingBook.Equal(d(500000)) {
		t.Fatalf("سال آخر نزولی تا اسقاط: پایانی %s", r.ClosingBook)
	}
}

func TestGainLoss(t *testing.T) {
	if g := GainLoss(d(7000000), d(10000000), d(4000000), d(0)); !g.Equal(d(1000000)) {
		t.Fatalf("سود: %s", g)
	}
	if g := GainLoss(d(5000000), d(10000000), d(4000000), d(500000)); !g.Equal(d(-500000)) {
		t.Fatalf("زیان: %s", g)
	}
}
