package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SettingsRepo struct{ db *pgxpool.Pool }

func NewSettingsRepo(db *pgxpool.Pool) *SettingsRepo { return &SettingsRepo{db: db} }

func (r *SettingsRepo) GetByYear(ctx context.Context, tenantID uuid.UUID, year int) (*domain.PayrollSettings, error) {
	s := &domain.PayrollSettings{}
	var bracketsJSON []byte
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, year_jalali,
		       minimum_wage_monthly, minimum_housing, minimum_food, child_allowance_default,
		       insurance_employee_rate, insurance_employer_rate, unemployment_rate,
		       tax_exemption_monthly, tax_brackets,
		       overtime_rate_multiplier,
		       salary_expense_account_id, employer_insurance_account_id,
		       salary_payable_account_id, insurance_payable_account_id,
		       tax_payable_account_id, loan_receivable_account_id,
		       created_at, updated_at
		FROM pay_settings
		WHERE tenant_id=$1 AND year_jalali=$2`,
		tenantID, year,
	).Scan(
		&s.ID, &s.TenantID, &s.YearJalali,
		&s.MinimumWageMonthly, &s.MinimumHousing, &s.MinimumFood, &s.ChildAllowanceDefault,
		&s.InsuranceEmployeeRate, &s.InsuranceEmployerRate, &s.UnemploymentRate,
		&s.TaxExemptionMonthly, &bracketsJSON,
		&s.OvertimeRateMultiplier,
		&s.SalaryExpenseAccountID, &s.EmployerInsuranceAccountID,
		&s.SalaryPayableAccountID, &s.InsurancePayableAccountID,
		&s.TaxPayableAccountID, &s.LoanReceivableAccountID,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if len(bracketsJSON) > 0 {
		_ = json.Unmarshal(bracketsJSON, &s.TaxBrackets)
	}
	if s.TaxBrackets == nil {
		s.TaxBrackets = []domain.TaxBracket{}
	}
	return s, nil
}

// Upsert — درج یا به‌روزرسانی تنظیمات سال
func (r *SettingsRepo) Upsert(ctx context.Context, s *domain.PayrollSettings) error {
	bracketsJSON, err := json.Marshal(s.TaxBrackets)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO pay_settings (
			id, tenant_id, year_jalali,
			minimum_wage_monthly, minimum_housing, minimum_food, child_allowance_default,
			insurance_employee_rate, insurance_employer_rate, unemployment_rate,
			tax_exemption_monthly, tax_brackets,
			overtime_rate_multiplier,
			salary_expense_account_id, employer_insurance_account_id,
			salary_payable_account_id, insurance_payable_account_id,
			tax_payable_account_id, loan_receivable_account_id
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,
			$14,$15,$16,$17,$18,$19
		)
		ON CONFLICT (tenant_id, year_jalali) DO UPDATE SET
			minimum_wage_monthly = EXCLUDED.minimum_wage_monthly,
			minimum_housing = EXCLUDED.minimum_housing,
			minimum_food = EXCLUDED.minimum_food,
			child_allowance_default = EXCLUDED.child_allowance_default,
			insurance_employee_rate = EXCLUDED.insurance_employee_rate,
			insurance_employer_rate = EXCLUDED.insurance_employer_rate,
			unemployment_rate = EXCLUDED.unemployment_rate,
			tax_exemption_monthly = EXCLUDED.tax_exemption_monthly,
			tax_brackets = EXCLUDED.tax_brackets,
			overtime_rate_multiplier = EXCLUDED.overtime_rate_multiplier,
			salary_expense_account_id = EXCLUDED.salary_expense_account_id,
			employer_insurance_account_id = EXCLUDED.employer_insurance_account_id,
			salary_payable_account_id = EXCLUDED.salary_payable_account_id,
			insurance_payable_account_id = EXCLUDED.insurance_payable_account_id,
			tax_payable_account_id = EXCLUDED.tax_payable_account_id,
			loan_receivable_account_id = EXCLUDED.loan_receivable_account_id,
			updated_at = NOW()`,
		s.ID, s.TenantID, s.YearJalali,
		s.MinimumWageMonthly, s.MinimumHousing, s.MinimumFood, s.ChildAllowanceDefault,
		s.InsuranceEmployeeRate, s.InsuranceEmployerRate, s.UnemploymentRate,
		s.TaxExemptionMonthly, bracketsJSON,
		s.OvertimeRateMultiplier,
		s.SalaryExpenseAccountID, s.EmployerInsuranceAccountID,
		s.SalaryPayableAccountID, s.InsurancePayableAccountID,
		s.TaxPayableAccountID, s.LoanReceivableAccountID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *SettingsRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.PayrollSettings, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, year_jalali,
		       minimum_wage_monthly, minimum_housing, minimum_food, child_allowance_default,
		       insurance_employee_rate, insurance_employer_rate, unemployment_rate,
		       tax_exemption_monthly, tax_brackets,
		       overtime_rate_multiplier,
		       salary_expense_account_id, employer_insurance_account_id,
		       salary_payable_account_id, insurance_payable_account_id,
		       tax_payable_account_id, loan_receivable_account_id,
		       created_at, updated_at
		FROM pay_settings
		WHERE tenant_id=$1
		ORDER BY year_jalali DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.PayrollSettings, 0)
	for rows.Next() {
		s := &domain.PayrollSettings{}
		var bracketsJSON []byte
		if err := rows.Scan(
			&s.ID, &s.TenantID, &s.YearJalali,
			&s.MinimumWageMonthly, &s.MinimumHousing, &s.MinimumFood, &s.ChildAllowanceDefault,
			&s.InsuranceEmployeeRate, &s.InsuranceEmployerRate, &s.UnemploymentRate,
			&s.TaxExemptionMonthly, &bracketsJSON,
			&s.OvertimeRateMultiplier,
			&s.SalaryExpenseAccountID, &s.EmployerInsuranceAccountID,
			&s.SalaryPayableAccountID, &s.InsurancePayableAccountID,
			&s.TaxPayableAccountID, &s.LoanReceivableAccountID,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if len(bracketsJSON) > 0 {
			_ = json.Unmarshal(bracketsJSON, &s.TaxBrackets)
		}
		if s.TaxBrackets == nil {
			s.TaxBrackets = []domain.TaxBracket{}
		}
		out = append(out, s)
	}
	return out, nil
}
