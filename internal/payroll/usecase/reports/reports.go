// Package reports — گزارش‌های ماهانه و سالانه payroll
//
// همه گزارش‌ها بر اساس فیش‌های قطعی شده (finalized یا paid) محاسبه می‌شوند.
// فیش‌های draft در گزارش‌ها لحاظ نمی‌شوند.
package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// ── ۱) خلاصه‌ی دوره ───────────────────────────────────────────────
// PeriodSummaryRow — هر سطر یک فیش با اطلاعات کامل پرسنل و مبالغ

type PeriodSummaryRow struct {
	SlipID                 string          `json:"slip_id"`
	SlipNo                 string          `json:"slip_no"`
	EmployeeID             string          `json:"employee_id"`
	EmployeeName           string          `json:"employee_name"`
	PersonnelCode          string          `json:"personnel_code"`
	NationalID             string          `json:"national_id"`
	InsuranceNo            string          `json:"insurance_no"`
	BankSheba              string          `json:"bank_sheba"`
	WorkingDays            decimal.Decimal `json:"working_days"`
	BaseSalary             decimal.Decimal `json:"base_salary"`
	TotalEarnings          decimal.Decimal `json:"total_earnings"`
	InsuranceEmployeeShare decimal.Decimal `json:"insurance_employee_share"`
	InsuranceEmployerShare decimal.Decimal `json:"insurance_employer_share"`
	UnemploymentInsurance  decimal.Decimal `json:"unemployment_insurance"`
	Tax                    decimal.Decimal `json:"tax"`
	TotalDeductions        decimal.Decimal `json:"total_deductions"`
	NetPayable             decimal.Decimal `json:"net_payable"`
	Status                 string          `json:"status"`
}

func (r *Repo) PeriodSummary(ctx context.Context, tenantID, periodID uuid.UUID) ([]*PeriodSummaryRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			s.id, s.slip_no,
			s.employee_id,
			COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,'') AS emp_name,
			COALESCE(e.personnel_code,''),
			COALESCE(e.national_id,''),
			COALESCE(e.insurance_no,''),
			COALESCE(e.bank_sheba,''),
			s.working_days,
			s.base_salary_actual,
			s.total_earnings,
			s.insurance_employee_share,
			s.insurance_employer_share,
			s.unemployment_insurance,
			s.tax,
			s.total_deductions,
			s.net_payable,
			s.status
		FROM pay_slips s
		LEFT JOIN pay_employees e ON e.id = s.employee_id
		WHERE s.tenant_id = $1 AND s.period_id = $2
		  AND s.status IN ('finalized','paid')
		ORDER BY e.personnel_code, e.last_name`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := make([]*PeriodSummaryRow, 0)
	for rows.Next() {
		row := &PeriodSummaryRow{}
		if err := rows.Scan(
			&row.SlipID, &row.SlipNo, &row.EmployeeID, &row.EmployeeName,
			&row.PersonnelCode, &row.NationalID, &row.InsuranceNo, &row.BankSheba,
			&row.WorkingDays, &row.BaseSalary, &row.TotalEarnings,
			&row.InsuranceEmployeeShare, &row.InsuranceEmployerShare, &row.UnemploymentInsurance,
			&row.Tax, &row.TotalDeductions, &row.NetPayable, &row.Status,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۲) خلاصه سالانه ─────────────────────────────────────────────
// AnnualSummaryRow — جمع ماهانه برای یک سال جلالی

type AnnualSummaryRow struct {
	Month               int             `json:"month"`
	MonthName           string          `json:"month_name"`
	SlipCount           int             `json:"slip_count"`
	TotalEarnings       decimal.Decimal `json:"total_earnings"`
	TotalInsuranceEmp   decimal.Decimal `json:"total_insurance_employee"`
	TotalInsuranceEmpr  decimal.Decimal `json:"total_insurance_employer"`
	TotalUnemployment   decimal.Decimal `json:"total_unemployment"`
	TotalTax            decimal.Decimal `json:"total_tax"`
	TotalNetPayable     decimal.Decimal `json:"total_net_payable"`
	PeriodID            *string         `json:"period_id"`
	PeriodStatus        string          `json:"period_status"`
}

var jalaliMonthNames = []string{
	"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
	"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
}

func (r *Repo) AnnualSummary(ctx context.Context, tenantID uuid.UUID, year int) ([]*AnnualSummaryRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			p.month_jalali,
			p.id, p.status,
			COALESCE(COUNT(s.id) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.total_earnings) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.insurance_employee_share) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.insurance_employer_share) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.unemployment_insurance) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.tax) FILTER (WHERE s.status IN ('finalized','paid')), 0),
			COALESCE(SUM(s.net_payable) FILTER (WHERE s.status IN ('finalized','paid')), 0)
		FROM pay_periods p
		LEFT JOIN pay_slips s ON s.period_id = p.id AND s.tenant_id = p.tenant_id
		WHERE p.tenant_id = $1 AND p.year_jalali = $2
		GROUP BY p.month_jalali, p.id, p.status
		ORDER BY p.month_jalali`,
		tenantID, year)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := make([]*AnnualSummaryRow, 0)
	for rows.Next() {
		row := &AnnualSummaryRow{}
		var pid string
		if err := rows.Scan(
			&row.Month, &pid, &row.PeriodStatus,
			&row.SlipCount, &row.TotalEarnings,
			&row.TotalInsuranceEmp, &row.TotalInsuranceEmpr, &row.TotalUnemployment,
			&row.TotalTax, &row.TotalNetPayable,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if row.Month >= 1 && row.Month <= 12 {
			row.MonthName = jalaliMonthNames[row.Month-1]
		}
		row.PeriodID = &pid
		out = append(out, row)
	}
	return out, nil
}

// ── ۳) گزارش بیمه ماهانه ─────────────────────────────────────────
// InsuranceRow — هر پرسنل با اطلاعات بیمه

type InsuranceRow struct {
	EmployeeID             string          `json:"employee_id"`
	EmployeeName           string          `json:"employee_name"`
	PersonnelCode          string          `json:"personnel_code"`
	NationalID             string          `json:"national_id"`
	InsuranceNo            string          `json:"insurance_no"`
	WorkingDays            decimal.Decimal `json:"working_days"`
	TotalEarnings          decimal.Decimal `json:"total_earnings"`
	InsuranceBase          decimal.Decimal `json:"insurance_base"`
	EmployeeShare          decimal.Decimal `json:"employee_share"`           // ۷٪
	EmployerShare          decimal.Decimal `json:"employer_share"`           // ۲۰٪
	UnemploymentInsurance  decimal.Decimal `json:"unemployment_insurance"`   // ۳٪
	TotalDue               decimal.Decimal `json:"total_due"`
}

func (r *Repo) InsuranceReport(ctx context.Context, tenantID, periodID uuid.UUID) ([]*InsuranceRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			s.employee_id,
			COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
			COALESCE(e.personnel_code,''),
			COALESCE(e.national_id,''),
			COALESCE(e.insurance_no,''),
			s.working_days,
			s.total_earnings,
			s.total_earnings AS insurance_base,
			s.insurance_employee_share,
			s.insurance_employer_share,
			s.unemployment_insurance,
			(s.insurance_employee_share + s.insurance_employer_share + s.unemployment_insurance) AS total_due
		FROM pay_slips s
		LEFT JOIN pay_employees e ON e.id = s.employee_id
		WHERE s.tenant_id = $1 AND s.period_id = $2
		  AND s.status IN ('finalized','paid')
		  AND (s.insurance_employee_share > 0 OR s.insurance_employer_share > 0)
		ORDER BY e.personnel_code`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*InsuranceRow, 0)
	for rows.Next() {
		row := &InsuranceRow{}
		if err := rows.Scan(
			&row.EmployeeID, &row.EmployeeName, &row.PersonnelCode,
			&row.NationalID, &row.InsuranceNo,
			&row.WorkingDays, &row.TotalEarnings, &row.InsuranceBase,
			&row.EmployeeShare, &row.EmployerShare, &row.UnemploymentInsurance,
			&row.TotalDue,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۴) گزارش مالیات ماهانه ────────────────────────────────────────
// TaxRow — هر پرسنل با مالیات کسر شده

type TaxRow struct {
	EmployeeID    string          `json:"employee_id"`
	EmployeeName  string          `json:"employee_name"`
	PersonnelCode string          `json:"personnel_code"`
	NationalID    string          `json:"national_id"`
	WorkingDays   decimal.Decimal `json:"working_days"`
	TotalEarnings decimal.Decimal `json:"total_earnings"`
	TaxableIncome decimal.Decimal `json:"taxable_income"`
	Tax           decimal.Decimal `json:"tax"`
}

func (r *Repo) TaxReport(ctx context.Context, tenantID, periodID uuid.UUID) ([]*TaxRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			s.employee_id,
			COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
			COALESCE(e.personnel_code,''),
			COALESCE(e.national_id,''),
			s.working_days,
			s.total_earnings,
			(s.total_earnings - s.insurance_employee_share) AS taxable_income,
			s.tax
		FROM pay_slips s
		LEFT JOIN pay_employees e ON e.id = s.employee_id
		WHERE s.tenant_id = $1 AND s.period_id = $2
		  AND s.status IN ('finalized','paid')
		  AND s.tax > 0
		ORDER BY e.personnel_code`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*TaxRow, 0)
	for rows.Next() {
		row := &TaxRow{}
		if err := rows.Scan(
			&row.EmployeeID, &row.EmployeeName, &row.PersonnelCode, &row.NationalID,
			&row.WorkingDays, &row.TotalEarnings, &row.TaxableIncome, &row.Tax,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۵) فایل پرداخت بانکی ─────────────────────────────────────────
// BankPaymentRow — ردیف فایل پرداخت بانکی (شبا + مبلغ)

type BankPaymentRow struct {
	EmployeeID    string          `json:"employee_id"`
	EmployeeName  string          `json:"employee_name"`
	PersonnelCode string          `json:"personnel_code"`
	NationalID    string          `json:"national_id"`
	BankSheba     string          `json:"bank_sheba"`
	BankAccountNo string          `json:"bank_account_no"`
	NetPayable    decimal.Decimal `json:"net_payable"`
}

func (r *Repo) BankPayment(ctx context.Context, tenantID, periodID uuid.UUID) ([]*BankPaymentRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			s.employee_id,
			COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
			COALESCE(e.personnel_code,''),
			COALESCE(e.national_id,''),
			COALESCE(e.bank_sheba,''),
			COALESCE(e.bank_account_no,''),
			s.net_payable
		FROM pay_slips s
		LEFT JOIN pay_employees e ON e.id = s.employee_id
		WHERE s.tenant_id = $1 AND s.period_id = $2
		  AND s.status = 'finalized'
		  AND s.net_payable > 0
		ORDER BY e.personnel_code`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*BankPaymentRow, 0)
	for rows.Next() {
		row := &BankPaymentRow{}
		if err := rows.Scan(
			&row.EmployeeID, &row.EmployeeName, &row.PersonnelCode,
			&row.NationalID, &row.BankSheba, &row.BankAccountNo,
			&row.NetPayable,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}
