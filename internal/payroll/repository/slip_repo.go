package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SlipRepo struct{ db *pgxpool.Pool }

func NewSlipRepo(db *pgxpool.Pool) *SlipRepo { return &SlipRepo{db: db} }

const slipSelectColumns = `s.id, s.tenant_id, s.period_id, s.employee_id, s.contract_id, s.slip_no,
	s.working_days, s.vacation_days, s.sick_days, s.unpaid_leave_days, s.overtime_hours,
	s.base_salary_actual, s.housing_allowance, s.food_allowance,
	s.child_allowance, s.transportation_allowance, s.overtime_amount, s.bonus,
	s.other_earnings, s.total_earnings,
	s.insurance_employee_share, s.insurance_employer_share, s.unemployment_insurance,
	s.tax, s.loan_deduction, s.advance_deduction, s.other_deductions, s.total_deductions,
	s.net_payable,
	s.status, s.payment_method, s.payment_date, COALESCE(s.payment_ref,''), s.paid_at,
	COALESCE(s.notes,''), s.created_at, s.updated_at,
	COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
	COALESCE(e.personnel_code,''), COALESCE(e.bank_sheba,''),
	COALESCE(c.contract_no,''),
	p.period_no, p.year_jalali, p.month_jalali`

const slipJoins = `FROM pay_slips s
	LEFT JOIN pay_employees e ON e.id = s.employee_id
	LEFT JOIN pay_contracts c ON c.id = s.contract_id
	LEFT JOIN pay_periods   p ON p.id = s.period_id`

func scanSlip(row pgx.Row) (*domain.PayrollSlip, error) {
	s := &domain.PayrollSlip{}
	var otherEarningsJSON, otherDedsJSON []byte
	err := row.Scan(
		&s.ID, &s.TenantID, &s.PeriodID, &s.EmployeeID, &s.ContractID, &s.SlipNo,
		&s.WorkingDays, &s.VacationDays, &s.SickDays, &s.UnpaidLeaveDays, &s.OvertimeHours,
		&s.BaseSalaryActual, &s.HousingAllowance, &s.FoodAllowance,
		&s.ChildAllowance, &s.TransportationAllowance, &s.OvertimeAmount, &s.Bonus,
		&otherEarningsJSON, &s.TotalEarnings,
		&s.InsuranceEmployeeShare, &s.InsuranceEmployerShare, &s.UnemploymentInsurance,
		&s.Tax, &s.LoanDeduction, &s.AdvanceDeduction, &otherDedsJSON, &s.TotalDeductions,
		&s.NetPayable,
		&s.Status, &s.PaymentMethod, &s.PaymentDate, &s.PaymentRef, &s.PaidAt,
		&s.Notes, &s.CreatedAt, &s.UpdatedAt,
		&s.EmployeeName, &s.EmployeePersonnelCode, &s.EmployeeBankSheba,
		&s.ContractNo, &s.PeriodNo, &s.PeriodYearJalali, &s.PeriodMonthJalali,
	)
	if err != nil {
		return nil, err
	}
	s.EmployeeName = strings.TrimSpace(s.EmployeeName)
	if len(otherEarningsJSON) > 0 {
		_ = json.Unmarshal(otherEarningsJSON, &s.OtherEarnings)
	}
	if len(otherDedsJSON) > 0 {
		_ = json.Unmarshal(otherDedsJSON, &s.OtherDeductions)
	}
	if s.OtherEarnings == nil {
		s.OtherEarnings = []domain.OtherEarning{}
	}
	if s.OtherDeductions == nil {
		s.OtherDeductions = []domain.OtherDeductionEntry{}
	}
	return s, nil
}

func (r *SlipRepo) Create(ctx context.Context, s *domain.PayrollSlip) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	oeJSON, _ := json.Marshal(s.OtherEarnings)
	if len(oeJSON) == 0 {
		oeJSON = []byte("[]")
	}
	odJSON, _ := json.Marshal(s.OtherDeductions)
	if len(odJSON) == 0 {
		odJSON = []byte("[]")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_slips (
			id, tenant_id, period_id, employee_id, contract_id, slip_no,
			working_days, vacation_days, sick_days, unpaid_leave_days, overtime_hours,
			base_salary_actual, housing_allowance, food_allowance,
			child_allowance, transportation_allowance, overtime_amount, bonus,
			other_earnings, total_earnings,
			insurance_employee_share, insurance_employer_share, unemployment_insurance,
			tax, loan_deduction, advance_deduction, other_deductions, total_deductions,
			net_payable, status, notes
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,
			$12,$13,$14,$15,$16,$17,$18,$19,$20,
			$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,NULLIF($31,'')
		)`,
		s.ID, s.TenantID, s.PeriodID, s.EmployeeID, s.ContractID, s.SlipNo,
		s.WorkingDays, s.VacationDays, s.SickDays, s.UnpaidLeaveDays, s.OvertimeHours,
		s.BaseSalaryActual, s.HousingAllowance, s.FoodAllowance,
		s.ChildAllowance, s.TransportationAllowance, s.OvertimeAmount, s.Bonus,
		oeJSON, s.TotalEarnings,
		s.InsuranceEmployeeShare, s.InsuranceEmployerShare, s.UnemploymentInsurance,
		s.Tax, s.LoanDeduction, s.AdvanceDeduction, odJSON, s.TotalDeductions,
		s.NetPayable, s.Status, s.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			if strings.Contains(err.Error(), "slip_no") {
				return apperror.New("SLIP_NO_TAKEN", "این شماره فیش قبلاً ثبت شده است", 409)
			}
			return apperror.New("SLIP_EXISTS",
				"برای این پرسنل در این دوره قبلاً فیش صادر شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *SlipRepo) Update(ctx context.Context, s *domain.PayrollSlip) error {
	oeJSON, _ := json.Marshal(s.OtherEarnings)
	if len(oeJSON) == 0 {
		oeJSON = []byte("[]")
	}
	odJSON, _ := json.Marshal(s.OtherDeductions)
	if len(odJSON) == 0 {
		odJSON = []byte("[]")
	}
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_slips SET
			working_days=$3, vacation_days=$4, sick_days=$5, unpaid_leave_days=$6, overtime_hours=$7,
			base_salary_actual=$8, housing_allowance=$9, food_allowance=$10,
			child_allowance=$11, transportation_allowance=$12, overtime_amount=$13, bonus=$14,
			other_earnings=$15, total_earnings=$16,
			insurance_employee_share=$17, insurance_employer_share=$18, unemployment_insurance=$19,
			tax=$20, loan_deduction=$21, advance_deduction=$22, other_deductions=$23, total_deductions=$24,
			net_payable=$25, notes=NULLIF($26,''), updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		s.TenantID, s.ID,
		s.WorkingDays, s.VacationDays, s.SickDays, s.UnpaidLeaveDays, s.OvertimeHours,
		s.BaseSalaryActual, s.HousingAllowance, s.FoodAllowance,
		s.ChildAllowance, s.TransportationAllowance, s.OvertimeAmount, s.Bonus,
		oeJSON, s.TotalEarnings,
		s.InsuranceEmployeeShare, s.InsuranceEmployerShare, s.UnemploymentInsurance,
		s.Tax, s.LoanDeduction, s.AdvanceDeduction, odJSON, s.TotalDeductions,
		s.NetPayable, s.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("SLIP_NOT_FOUND", "فیش یافت نشد", 404)
	}
	return nil
}

func (r *SlipRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: نباید paid باشد
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM pay_slips WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SLIP_NOT_FOUND", "فیش یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if status == string(domain.SlipPaid) {
		return apperror.New("SLIP_PAID", "فیش پرداخت‌شده قابل حذف نیست", 409)
	}
	_, err = r.db.Exec(ctx, `DELETE FROM pay_slips WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *SlipRepo) DeleteByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM pay_slips WHERE tenant_id=$1 AND period_id=$2 AND status='draft'`,
		tenantID, periodID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *SlipRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.PayrollSlip, error) {
	s, err := scanSlip(r.db.QueryRow(ctx,
		`SELECT `+slipSelectColumns+` `+slipJoins+` WHERE s.tenant_id=$1 AND s.id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SLIP_NOT_FOUND", "فیش یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *SlipRepo) GetByPeriodEmployee(ctx context.Context, tenantID, periodID, employeeID uuid.UUID) (*domain.PayrollSlip, error) {
	s, err := scanSlip(r.db.QueryRow(ctx,
		`SELECT `+slipSelectColumns+` `+slipJoins+`
		 WHERE s.tenant_id=$1 AND s.period_id=$2 AND s.employee_id=$3`,
		tenantID, periodID, employeeID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *SlipRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.SlipListFilter) ([]*domain.PayrollSlip, int64, error) {
	args := []any{tenantID}
	conds := []string{"s.tenant_id=$1"}
	if filter.PeriodID != nil {
		args = append(args, *filter.PeriodID)
		conds = append(conds, "s.period_id=$"+itoa(len(args)))
	}
	if filter.EmployeeID != nil {
		args = append(args, *filter.EmployeeID)
		conds = append(conds, "s.employee_id=$"+itoa(len(args)))
	}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "s.status=$"+itoa(len(args)))
	}
	if sx := strings.TrimSpace(filter.Search); sx != "" {
		args = append(args, "%"+sx+"%")
		i := itoa(len(args))
		conds = append(conds, "(s.slip_no ILIKE $"+i+" OR e.first_name ILIKE $"+i+" OR e.last_name ILIKE $"+i+" OR e.personnel_code ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_slips s LEFT JOIN pay_employees e ON e.id = s.employee_id WHERE `+where,
		args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 500 {
		per = 50
	}
	args = append(args, per, (page-1)*per)
	q := `SELECT ` + slipSelectColumns + ` ` + slipJoins + `
		WHERE ` + where + `
		ORDER BY s.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.PayrollSlip, 0)
	for rows.Next() {
		s, err := scanSlip(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, total, nil
}

func (r *SlipRepo) ListByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) ([]*domain.PayrollSlip, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+slipSelectColumns+` `+slipJoins+`
		 WHERE s.tenant_id=$1 AND s.period_id=$2
		 ORDER BY e.personnel_code`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.PayrollSlip, 0)
	for rows.Next() {
		s, err := scanSlip(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *SlipRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.PayrollSlipStatus) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE pay_slips SET status=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("SLIP_NOT_FOUND", "فیش یافت نشد", 404)
	}
	return nil
}

func (r *SlipRepo) MarkPaid(ctx context.Context, tenantID, id uuid.UUID, in domain.PaySlipInput) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_slips SET
			status='paid',
			payment_method=$3,
			payment_date=$4,
			payment_ref=NULLIF($5,''),
			paid_at=NOW(),
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, in.PaymentMethod, in.PaymentDate, in.PaymentRef)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("SLIP_NOT_FOUND", "فیش یافت نشد", 404)
	}
	return nil
}

func (r *SlipRepo) NextSlipNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const prefix = "SLP-"
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(slip_no FROM 5)::int), 0)
		FROM pay_slips
		WHERE tenant_id=$1 AND slip_no ~ '^SLP-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%06d", prefix, maxNum+1), nil
}
