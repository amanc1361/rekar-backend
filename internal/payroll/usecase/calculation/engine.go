// Package calculation — موتور محاسبه فیش حقوقی
//
// منطق:
//   ۱. حقوق پایه نسبت روزهای واقعی کار به ۳۰
//   ۲. مزایا (مسکن، بن، اولاد، ایاب و ذهاب) — کامل اگر روزهای کار > ۰
//   ۳. اضافه‌کاری = ساعات اضافه‌کار × (حقوق پایه / (روزهای کاری × ساعات روزانه)) × ضریب
//   ۴. سهم بیمه کارمند = جمع کل دریافتی × ۷٪
//   ۵. سهم بیمه کارفرما = جمع کل دریافتی × (۲۰٪ + ۳٪ بیمه بیکاری)
//   ۶. مالیات: پلکانی روی (جمع کل - معافیت - بیمه کارمند)
//   ۷. خالص پرداختی = جمع کل - بیمه کارمند - مالیات - قسط وام
//
// همه‌ی توابع pure هستند و قابل تست.
package calculation

import (
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
)

// Input — ورودی محاسبه فیش
type Input struct {
	Contract *domain.EmploymentContract
	Settings *domain.PayrollSettings
	Employee *domain.Employee // برای حق اولاد (تعداد فرزند)

	// روزها
	WorkingDays     decimal.Decimal // روزهای واقعی کار در ماه
	VacationDays    decimal.Decimal // مرخصی استحقاقی (با حقوق)
	SickDays        decimal.Decimal // مرخصی استعلاجی (بیمه پرداخت می‌کند، ما هم مثل کار حساب می‌کنیم)
	UnpaidLeaveDays decimal.Decimal // مرخصی بدون حقوق

	// اضافه‌کار
	OvertimeHours decimal.Decimal

	// پاداش غیر ثابت (فقط این ماه)
	Bonus decimal.Decimal

	// کسورات اضافه
	LoanDeduction    decimal.Decimal // قسط وام
	AdvanceDeduction decimal.Decimal // مساعده
	OtherDeductions  decimal.Decimal // سایر کسورات
}

// Result — خروجی محاسبه فیش
type Result struct {
	// روزها (echo)
	WorkingDays     decimal.Decimal
	PayableDays     decimal.Decimal // روزهای حقوق‌دار = working + vacation + sick
	OvertimeHours   decimal.Decimal

	// دریافتی‌ها
	BaseSalaryActual        decimal.Decimal
	HousingAllowance        decimal.Decimal
	FoodAllowance           decimal.Decimal
	ChildAllowance          decimal.Decimal
	TransportationAllowance decimal.Decimal
	OtherAllowancesTotal    decimal.Decimal
	OvertimeAmount          decimal.Decimal
	Bonus                   decimal.Decimal
	TotalEarnings           decimal.Decimal

	// محاسبات میانی
	HourlyRate              decimal.Decimal // نرخ ساعتی برای اضافه‌کار
	InsuranceBase           decimal.Decimal // مبنای محاسبه بیمه

	// کسورات
	InsuranceEmployeeShare decimal.Decimal // ۷٪ از کارمند کسر
	InsuranceEmployerShare decimal.Decimal // ۲۰٪ هزینه کارفرما
	UnemploymentInsurance  decimal.Decimal // ۳٪ هزینه کارفرما
	TaxableIncome          decimal.Decimal // درآمد مشمول مالیات
	Tax                    decimal.Decimal
	LoanDeduction          decimal.Decimal
	AdvanceDeduction       decimal.Decimal
	OtherDeductions        decimal.Decimal
	TotalDeductions        decimal.Decimal // فقط آنچه از کارمند کسر می‌شود

	// خالص
	NetPayable decimal.Decimal
}

// Calculate — محاسبه‌ی کامل فیش حقوقی
func Calculate(in Input) Result {
	c := in.Contract
	s := in.Settings
	r := Result{
		WorkingDays:   in.WorkingDays,
		OvertimeHours: in.OvertimeHours,
		Bonus:         in.Bonus,
	}

	// روزهای حقوق‌دار: کار + مرخصی استحقاقی + استعلاجی
	r.PayableDays = in.WorkingDays.Add(in.VacationDays).Add(in.SickDays)

	// تعداد روزهای کاری ماه (از حکم)
	workingDaysPerMonth := decimal.NewFromInt(int64(c.WorkingDaysPerMonth))
	if workingDaysPerMonth.IsZero() {
		workingDaysPerMonth = decimal.NewFromInt(30)
	}

	// ── دریافتی‌ها ────────────────────────────────────────────────

	// حقوق پایه نسبت روزها
	// base_salary_actual = base_salary × (payable_days / 30)
	if !r.PayableDays.IsZero() {
		r.BaseSalaryActual = c.BaseSalary.
			Mul(r.PayableDays).
			Div(workingDaysPerMonth).
			Round(2)
	}

	// مزایا: همه با هم نسبت روزها محاسبه می‌شوند (استاندارد سپیدار)
	dayRatio := decimal.Zero
	if !workingDaysPerMonth.IsZero() {
		dayRatio = r.PayableDays.Div(workingDaysPerMonth)
	}

	r.HousingAllowance = c.HousingAllowance.Mul(dayRatio).Round(2)
	r.FoodAllowance = c.FoodAllowance.Mul(dayRatio).Round(2)
	r.TransportationAllowance = c.TransportationAllowance.Mul(dayRatio).Round(2)

	// حق اولاد بر اساس تعداد فرزند پرسنل
	childCount := decimal.Zero
	if in.Employee != nil {
		childCount = decimal.NewFromInt(int64(in.Employee.ChildCount))
	}
	r.ChildAllowance = c.ChildAllowancePerChild.Mul(childCount).Mul(dayRatio).Round(2)

	// سایر مزایای ثابت
	otherSum := decimal.Zero
	for _, o := range c.OtherAllowances {
		otherSum = otherSum.Add(o.Amount)
	}
	r.OtherAllowancesTotal = otherSum.Mul(dayRatio).Round(2)

	// اضافه‌کاری
	// hourly_rate = base_salary / (working_days × working_hours)
	hoursPerMonth := workingDaysPerMonth.Mul(c.WorkingHoursPerDay)
	if !hoursPerMonth.IsZero() && !in.OvertimeHours.IsZero() {
		r.HourlyRate = c.BaseSalary.Div(hoursPerMonth)
		multiplier := s.OvertimeRateMultiplier
		if multiplier.IsZero() {
			multiplier = decimal.NewFromFloat(1.4)
		}
		r.OvertimeAmount = in.OvertimeHours.Mul(r.HourlyRate).Mul(multiplier).Round(2)
	}

	// جمع کل دریافتی
	r.TotalEarnings = r.BaseSalaryActual.
		Add(r.HousingAllowance).
		Add(r.FoodAllowance).
		Add(r.ChildAllowance).
		Add(r.TransportationAllowance).
		Add(r.OtherAllowancesTotal).
		Add(r.OvertimeAmount).
		Add(r.Bonus)

	// ── بیمه ─────────────────────────────────────────────────────

	r.InsuranceBase = r.TotalEarnings // مبنا = جمع کل (در نسخه ساده)

	if c.InsuranceIncludes {
		empRate := s.InsuranceEmployeeRate.Div(decimal.NewFromInt(100))
		emprRate := s.InsuranceEmployerRate.Div(decimal.NewFromInt(100))
		unempRate := s.UnemploymentRate.Div(decimal.NewFromInt(100))

		r.InsuranceEmployeeShare = r.InsuranceBase.Mul(empRate).Round(2)
		r.InsuranceEmployerShare = r.InsuranceBase.Mul(emprRate).Round(2)
		r.UnemploymentInsurance = r.InsuranceBase.Mul(unempRate).Round(2)
	}

	// ── مالیات ───────────────────────────────────────────────────

	if c.TaxIncludes {
		// درآمد مشمول = جمع کل - سهم بیمه کارمند
		taxableBase := r.TotalEarnings.Sub(r.InsuranceEmployeeShare)

		// کسر معافیت
		taxable := taxableBase.Sub(s.TaxExemptionMonthly)
		if taxable.IsNegative() {
			taxable = decimal.Zero
		}
		r.TaxableIncome = taxable
		r.Tax = computeProgressiveTax(taxable, s.TaxBrackets).Round(2)
	}

	// ── کسورات ────────────────────────────────────────────────────

	r.LoanDeduction = in.LoanDeduction
	r.AdvanceDeduction = in.AdvanceDeduction
	r.OtherDeductions = in.OtherDeductions

	r.TotalDeductions = r.InsuranceEmployeeShare.
		Add(r.Tax).
		Add(r.LoanDeduction).
		Add(r.AdvanceDeduction).
		Add(r.OtherDeductions)

	// ── خالص پرداختی ──────────────────────────────────────────────

	r.NetPayable = r.TotalEarnings.Sub(r.TotalDeductions)

	return r
}

// computeProgressiveTax — محاسبه مالیات پلکانی
//
// منطق: مبلغ مشمول در پله‌ها قرار می‌گیرد، نرخ هر پله روی slice مازاد بر سقف قبلی اعمال می‌شود.
// UpToAmount = 0 یعنی این پله بی‌سقف است (آخرین پله).
func computeProgressiveTax(taxable decimal.Decimal, brackets []domain.TaxBracket) decimal.Decimal {
	if taxable.IsZero() || taxable.IsNegative() {
		return decimal.Zero
	}
	if len(brackets) == 0 {
		return decimal.Zero
	}

	tax := decimal.Zero
	prevCap := decimal.Zero
	hundred := decimal.NewFromInt(100)
	remaining := taxable

	for i, b := range brackets {
		// تعیین سقف این پله
		isLast := i == len(brackets)-1
		var cap decimal.Decimal
		var unlimited bool
		if b.UpToAmount.IsZero() || isLast {
			unlimited = true
		} else {
			cap = b.UpToAmount
		}

		// slice = حداقل (cap, taxable) - prevCap
		var slice decimal.Decimal
		if unlimited {
			slice = remaining
		} else {
			if taxable.LessThanOrEqual(cap) {
				slice = taxable.Sub(prevCap)
				if slice.IsNegative() {
					slice = decimal.Zero
				}
			} else {
				slice = cap.Sub(prevCap)
			}
		}

		if slice.IsPositive() {
			rate := b.Rate.Div(hundred)
			tax = tax.Add(slice.Mul(rate))
			remaining = remaining.Sub(slice)
		}

		if unlimited || taxable.LessThanOrEqual(cap) || remaining.LessThanOrEqual(decimal.Zero) {
			break
		}
		prevCap = cap
	}

	return tax
}
