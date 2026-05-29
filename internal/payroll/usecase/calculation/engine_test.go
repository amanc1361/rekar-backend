package calculation

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
)

func d(s string) decimal.Decimal {
	v, _ := decimal.NewFromString(s)
	return v
}

func defaultSettings() *domain.PayrollSettings {
	s := domain.DefaultSettings1404()
	return s
}

func TestCalculate_FullMonth_NoOvertime(t *testing.T) {
	// سناریوی پایه: کارمند با حقوق ۲۰ میلیون تومان (۲۰۰ میلیون ریال)، ۳۰ روز کار
	c := &domain.EmploymentContract{
		WorkingDaysPerMonth: 30,
		WorkingHoursPerDay:  d("8"),
		BaseSalary:          d("200000000"),
		HousingAllowance:    d("9000000"),
		FoodAllowance:       d("14000000"),
		InsuranceIncludes:   true,
		TaxIncludes:         true,
	}
	emp := &domain.Employee{ChildCount: 0}
	in := Input{
		Contract:    c,
		Settings:    defaultSettings(),
		Employee:    emp,
		WorkingDays: d("30"),
	}
	r := Calculate(in)

	// حقوق پایه واقعی برابر حقوق پایه (نسبت ۳۰/۳۰)
	if !r.BaseSalaryActual.Equal(d("200000000")) {
		t.Errorf("BaseSalaryActual: want 200000000, got %s", r.BaseSalaryActual)
	}
	// جمع کل = ۲۰۰م + ۹م + ۱۴م = ۲۲۳م
	expectedTotal := d("223000000")
	if !r.TotalEarnings.Equal(expectedTotal) {
		t.Errorf("TotalEarnings: want %s, got %s", expectedTotal, r.TotalEarnings)
	}
	// سهم بیمه کارمند = ۲۲۳م × ۷٪
	expectedEmpIns := d("15610000")
	if !r.InsuranceEmployeeShare.Equal(expectedEmpIns) {
		t.Errorf("InsuranceEmployeeShare: want %s, got %s", expectedEmpIns, r.InsuranceEmployeeShare)
	}
	// خالص پرداختی > 0
	if !r.NetPayable.IsPositive() {
		t.Errorf("NetPayable should be positive, got %s", r.NetPayable)
	}
}

func TestCalculate_HalfMonth(t *testing.T) {
	// ۱۵ روز کار → حقوق پایه نصف
	c := &domain.EmploymentContract{
		WorkingDaysPerMonth: 30,
		WorkingHoursPerDay:  d("8"),
		BaseSalary:          d("200000000"),
		HousingAllowance:    d("10000000"),
		InsuranceIncludes:   true,
		TaxIncludes:         true,
	}
	in := Input{
		Contract:    c,
		Settings:    defaultSettings(),
		Employee:    &domain.Employee{},
		WorkingDays: d("15"),
	}
	r := Calculate(in)

	if !r.BaseSalaryActual.Equal(d("100000000")) {
		t.Errorf("BaseSalaryActual half: want 100000000, got %s", r.BaseSalaryActual)
	}
	if !r.HousingAllowance.Equal(d("5000000")) {
		t.Errorf("HousingAllowance half: want 5000000, got %s", r.HousingAllowance)
	}
}

func TestCalculate_WithOvertime(t *testing.T) {
	// ۲۰ ساعت اضافه‌کار با ضریب ۱.۴
	c := &domain.EmploymentContract{
		WorkingDaysPerMonth: 30,
		WorkingHoursPerDay:  d("8"),
		BaseSalary:          d("240000000"), // ساعتی = 240م/240ساعت = 1،000،000 ریال
		InsuranceIncludes:   false,
		TaxIncludes:         false,
	}
	in := Input{
		Contract:      c,
		Settings:      defaultSettings(),
		Employee:      &domain.Employee{},
		WorkingDays:   d("30"),
		OvertimeHours: d("20"),
	}
	r := Calculate(in)
	// hourly = 240م / 240 = 1،000،000
	// overtime = 20 × 1،000،000 × 1.4 = 28،000،000
	if !r.OvertimeAmount.Equal(d("28000000")) {
		t.Errorf("OvertimeAmount: want 28000000, got %s", r.OvertimeAmount)
	}
}

func TestCalculate_ChildAllowance(t *testing.T) {
	c := &domain.EmploymentContract{
		WorkingDaysPerMonth:    30,
		WorkingHoursPerDay:     d("8"),
		BaseSalary:             d("200000000"),
		ChildAllowancePerChild: d("8000000"),
		InsuranceIncludes:      false,
		TaxIncludes:            false,
	}
	emp := &domain.Employee{ChildCount: 3}
	in := Input{
		Contract:    c,
		Settings:    defaultSettings(),
		Employee:    emp,
		WorkingDays: d("30"),
	}
	r := Calculate(in)
	// حق اولاد = 8م × 3 فرزند = 24م
	if !r.ChildAllowance.Equal(d("24000000")) {
		t.Errorf("ChildAllowance: want 24000000, got %s", r.ChildAllowance)
	}
}

func TestCalculate_NoInsurance_NoTax(t *testing.T) {
	c := &domain.EmploymentContract{
		WorkingDaysPerMonth: 30,
		WorkingHoursPerDay:  d("8"),
		BaseSalary:          d("100000000"),
		InsuranceIncludes:   false,
		TaxIncludes:         false,
	}
	in := Input{
		Contract:    c,
		Settings:    defaultSettings(),
		Employee:    &domain.Employee{},
		WorkingDays: d("30"),
	}
	r := Calculate(in)
	if !r.InsuranceEmployeeShare.IsZero() {
		t.Errorf("InsuranceEmployeeShare: want 0, got %s", r.InsuranceEmployeeShare)
	}
	if !r.Tax.IsZero() {
		t.Errorf("Tax: want 0, got %s", r.Tax)
	}
}

func TestProgressiveTax_BelowExemption(t *testing.T) {
	// درآمد مشمول صفر → مالیات صفر
	settings := defaultSettings()
	r := computeProgressiveTax(decimal.Zero, settings.TaxBrackets)
	if !r.IsZero() {
		t.Errorf("tax for 0: want 0, got %s", r)
	}
}

func TestProgressiveTax_FirstBracket(t *testing.T) {
	// settings default: پله ۱ تا ۵۷،۵۰۰،۰۰۰ ریال با نرخ ۱۰٪
	settings := defaultSettings()
	// درآمد مشمول ۵۰،۰۰۰،۰۰۰ (تماما در پله ۱)
	r := computeProgressiveTax(d("50000000"), settings.TaxBrackets)
	expected := d("5000000") // 50م × 10٪ = 5م
	if !r.Equal(expected) {
		t.Errorf("first bracket: want %s, got %s", expected, r)
	}
}

func TestProgressiveTax_AcrossBrackets(t *testing.T) {
	// settings default: پله ۱ تا ۵۷،۵۰۰،۰۰۰ (۱۰٪)، پله ۲ تا ۱۷۲،۵۰۰،۰۰۰ (۱۵٪)
	settings := defaultSettings()
	// درآمد ۱۰۰،۰۰۰،۰۰۰
	// پله ۱: 57،500،000 × 10٪ = 5،750،000
	// پله ۲: (100م - 57.5م) = 42.5م × 15٪ = 6،375،000
	// جمع = 12،125،000
	r := computeProgressiveTax(d("100000000"), settings.TaxBrackets)
	expected := d("12125000")
	if !r.Equal(expected) {
		t.Errorf("two brackets: want %s, got %s", expected, r)
	}
}
