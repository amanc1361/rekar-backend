package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── PayrollSettings (تنظیمات سالانه) ──────────────────────────────

// TaxBracket — یک پله از پلکان مالیات
type TaxBracket struct {
	UpToAmount decimal.Decimal `json:"up_to_amount"` // سقف این پله (در آخرین پله می‌تواند بسیار بزرگ باشد یا 0 یعنی نامحدود)
	Rate       decimal.Decimal `json:"rate"`         // درصد مالیات این پله (مثلاً 10.00)
}

type PayrollSettings struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	YearJalali int

	// حداقل‌ها
	MinimumWageMonthly    decimal.Decimal
	MinimumHousing        decimal.Decimal
	MinimumFood           decimal.Decimal
	ChildAllowanceDefault decimal.Decimal

	// بیمه (به درصد)
	InsuranceEmployeeRate decimal.Decimal // 7.00
	InsuranceEmployerRate decimal.Decimal // 20.00
	UnemploymentRate      decimal.Decimal // 3.00

	// مالیات
	TaxExemptionMonthly decimal.Decimal
	TaxBrackets         []TaxBracket

	// اضافه‌کاری
	OvertimeRateMultiplier decimal.Decimal // 1.40

	// سرفصل‌های پیش‌فرض (اختیاری)
	SalaryExpenseAccountID     *uuid.UUID
	EmployerInsuranceAccountID *uuid.UUID
	SalaryPayableAccountID     *uuid.UUID
	InsurancePayableAccountID  *uuid.UUID
	TaxPayableAccountID        *uuid.UUID
	LoanReceivableAccountID    *uuid.UUID

	CreatedAt time.Time
	UpdatedAt time.Time
}

type UpdatePayrollSettingsInput struct {
	MinimumWageMonthly    decimal.Decimal
	MinimumHousing        decimal.Decimal
	MinimumFood           decimal.Decimal
	ChildAllowanceDefault decimal.Decimal

	InsuranceEmployeeRate decimal.Decimal
	InsuranceEmployerRate decimal.Decimal
	UnemploymentRate      decimal.Decimal

	TaxExemptionMonthly decimal.Decimal
	TaxBrackets         []TaxBracket

	OvertimeRateMultiplier decimal.Decimal

	SalaryExpenseAccountID     *uuid.UUID
	EmployerInsuranceAccountID *uuid.UUID
	SalaryPayableAccountID     *uuid.UUID
	InsurancePayableAccountID  *uuid.UUID
	TaxPayableAccountID        *uuid.UUID
	LoanReceivableAccountID    *uuid.UUID
}

// DefaultSettings1404 — مقادیر پیش‌فرض برای سال ۱۴۰۴ (تقریبی، کاربر می‌تواند ویرایش کند)
func DefaultSettings1404() *PayrollSettings {
	d := func(s string) decimal.Decimal {
		v, _ := decimal.NewFromString(s)
		return v
	}
	return &PayrollSettings{
		YearJalali:            1404,
		MinimumWageMonthly:    d("119052000"), // ۱۱،۹۰۵،۲۰۰ تومان ≈ ۱۱۹،۰۵۲،۰۰۰ ریال
		MinimumHousing:        d("9000000"),   // ۹۰۰،۰۰۰ تومان حق مسکن
		MinimumFood:           d("14000000"),  // ۱،۴۰۰،۰۰۰ تومان بن خوار و بار
		ChildAllowanceDefault: d("8333000"),   // مبلغ تقریبی حق اولاد به ازای هر فرزند
		InsuranceEmployeeRate: d("7.00"),
		InsuranceEmployerRate: d("20.00"),
		UnemploymentRate:      d("3.00"),
		// معافیت ماهانه ۱۴۰۴: حدود ۱۴۴ میلیون تومان سالانه = ۱۲ میلیون تومان ماهانه = ۱۲۰،۰۰۰،۰۰۰ ریال
		TaxExemptionMonthly:    d("144000000"),
		OvertimeRateMultiplier: d("1.40"),
		// پلکان تقریبی ۱۴۰۴ (ماهانه) — تا سقف هر پله، نرخ مربوطه روی مازاد اعمال می‌شود.
		// مقادیر به ریال هستند. کاربر در Settings می‌تواند تنظیم کند.
		TaxBrackets: []TaxBracket{
			{UpToAmount: d("57500000"), Rate: d("10.00")},  // پله ۱: تا ۵۷،۵۰۰،۰۰۰ ریال مازاد بر معافیت → ۱۰٪
			{UpToAmount: d("172500000"), Rate: d("15.00")}, // پله ۲: تا ۱۷۲،۵۰۰،۰۰۰ → ۱۵٪
			{UpToAmount: d("402500000"), Rate: d("20.00")}, // پله ۳: تا ۴۰۲،۵۰۰،۰۰۰ → ۲۰٪
			{UpToAmount: d("0"), Rate: d("25.00")},          // پله ۴: مازاد → ۲۵٪ (UpToAmount=0 یعنی نامحدود)
		},
	}
}
