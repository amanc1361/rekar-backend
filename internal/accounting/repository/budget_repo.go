package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type budgetRepo struct{ db *pgxpool.Pool }

func NewBudgetRepo(db *pgxpool.Pool) domain.BudgetRepository {
	return &budgetRepo{db: db}
}

const budgetCols = `
	ab.id, ab.tenant_id, ab.fiscal_year_id, ab.account_id,
	ab.annual_budget, ab.monthly_budget, ab.budget_type, COALESCE(ab.notes,''),
	ab.created_at, ab.created_by, ab.updated_at,
	a.code, a.name, a.account_type
`

func scanBudget(row pgx.Row) (*domain.AccountBudget, error) {
	b := &domain.AccountBudget{}
	var monthly []byte
	var bType, accType string
	err := row.Scan(
		&b.ID, &b.TenantID, &b.FiscalYearID, &b.AccountID,
		&b.AnnualBudget, &monthly, &bType, &b.Notes,
		&b.CreatedAt, &b.CreatedBy, &b.UpdatedAt,
		&b.AccountCode, &b.AccountName, &accType,
	)
	if err != nil {
		return nil, err
	}
	b.BudgetType = domain.BudgetType(bType)
	b.AccountType = domain.AccountType(accType)
	if len(monthly) > 0 {
		var raw []string
		if err := json.Unmarshal(monthly, &raw); err == nil {
			b.MonthlyBudget = make([]decimal.Decimal, len(raw))
			for i, s := range raw {
				if d, err := decimal.NewFromString(s); err == nil {
					b.MonthlyBudget[i] = d
				}
			}
		}
	}
	return b, nil
}

func (r *budgetRepo) Upsert(
	ctx context.Context, in *domain.CreateAccountBudgetInput,
) (*domain.AccountBudget, error) {
	monthlyJSON := []byte("[]")
	if len(in.MonthlyBudget) > 0 {
		strs := make([]string, len(in.MonthlyBudget))
		for i, d := range in.MonthlyBudget {
			strs[i] = d.String()
		}
		monthlyJSON, _ = json.Marshal(strs)
	}

	bType := in.BudgetType
	if bType == "" {
		bType = domain.BudgetTypeSoft
	}

	// upsert
	_, err := r.db.Exec(ctx, `
		INSERT INTO account_budgets
		  (tenant_id, fiscal_year_id, account_id, annual_budget, monthly_budget,
		   budget_type, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id, fiscal_year_id, account_id)
		DO UPDATE SET
			annual_budget = EXCLUDED.annual_budget,
			monthly_budget = EXCLUDED.monthly_budget,
			budget_type = EXCLUDED.budget_type,
			notes = EXCLUDED.notes,
			updated_at = NOW()`,
		in.TenantID, in.FiscalYearID, in.AccountID, in.AnnualBudget, monthlyJSON,
		string(bType), in.Notes, in.CreatedBy,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("upsert budget: %w", err))
	}
	return r.Get(ctx, in.TenantID, in.FiscalYearID, in.AccountID)
}

func (r *budgetRepo) GetByID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AccountBudget, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+budgetCols+`
		 FROM account_budgets ab
		 JOIN ledger_accounts a ON a.id = ab.account_id
		 WHERE ab.id=$1 AND ab.tenant_id=$2`,
		id, tenantID)
	b, err := scanBudget(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BUDGET_NOT_FOUND", "بودجه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *budgetRepo) Get(
	ctx context.Context, tenantID, fyID, accountID uuid.UUID,
) (*domain.AccountBudget, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+budgetCols+`
		 FROM account_budgets ab
		 JOIN ledger_accounts a ON a.id = ab.account_id
		 WHERE ab.tenant_id=$1 AND ab.fiscal_year_id=$2 AND ab.account_id=$3`,
		tenantID, fyID, accountID)
	b, err := scanBudget(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BUDGET_NOT_FOUND", "بودجه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *budgetRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM account_budgets WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("BUDGET_NOT_FOUND", "بودجه یافت نشد", 404)
	}
	return nil
}

func (r *budgetRepo) ListByFy(
	ctx context.Context, tenantID, fyID uuid.UUID,
) ([]*domain.AccountBudget, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+budgetCols+`
		 FROM account_budgets ab
		 JOIN ledger_accounts a ON a.id = ab.account_id
		 WHERE ab.tenant_id=$1 AND ab.fiscal_year_id=$2
		 ORDER BY a.code`,
		tenantID, fyID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AccountBudget{}
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, b)
	}
	return result, nil
}

// ── Variance Report ─────────────────────────────────────────────
//
// منطق:
//   1. همه بودجه‌های FY را می‌گیریم (همراه با account info)
//   2. برای هر account، از v_account_actuals مقدار actual YTD را پیدا می‌کنیم
//   3. monthly breakdown هم محاسبه می‌کنیم
//   4. variance = actual - budget (مثبت = هزینه بیشتر از بودجه)
func (r *budgetRepo) GetVarianceReport(
	ctx context.Context, tenantID, fyID uuid.UUID, asOf time.Time,
	accountType *domain.AccountType,
) (*domain.VarianceReport, error) {
	report := &domain.VarianceReport{
		FiscalYearID: fyID,
		AsOfDate:     asOf,
		Lines:        []*domain.VarianceLine{},
	}

	// 1) همه بودجه‌ها + actual با left join
	args := []any{tenantID, fyID, asOf}
	typeFilter := ""
	if accountType != nil {
		typeFilter = " AND a.account_type = $4"
		args = append(args, string(*accountType))
	}

	q := `
	WITH budgets AS (
		SELECT ab.account_id, ab.annual_budget, ab.monthly_budget,
		       a.code, a.name, a.account_type
		FROM account_budgets ab
		JOIN ledger_accounts a ON a.id = ab.account_id
		WHERE ab.tenant_id = $1 AND ab.fiscal_year_id = $2` + typeFilter + `
	),
	actuals AS (
		SELECT
			a.id AS account_id,
			EXTRACT(MONTH FROM je.entry_date)::INT AS month_no,
			CASE
				WHEN a.account_type = 'revenue' THEN SUM(jl.credit) - SUM(jl.debit)
				WHEN a.account_type = 'expense' THEN SUM(jl.debit) - SUM(jl.credit)
				ELSE SUM(jl.debit) - SUM(jl.credit)
			END AS amount
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND je.entry_date <= $3
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL` + typeFilter + `
		GROUP BY a.id, a.account_type, EXTRACT(MONTH FROM je.entry_date)
	)
	SELECT
		b.account_id, b.code, b.name, b.account_type,
		b.annual_budget, b.monthly_budget,
		COALESCE(json_agg(json_build_object('m', ac.month_no, 'a', ac.amount::text)) FILTER (WHERE ac.month_no IS NOT NULL), '[]'::json) AS monthly_actuals
	FROM budgets b
	LEFT JOIN actuals ac ON ac.account_id = b.account_id
	GROUP BY b.account_id, b.code, b.name, b.account_type, b.annual_budget, b.monthly_budget
	ORDER BY b.code
	`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	for rows.Next() {
		line := &domain.VarianceLine{}
		var monthlyBudgetJSON, monthlyActualsJSON []byte
		var accType string
		err := rows.Scan(
			&line.AccountID, &line.AccountCode, &line.AccountName, &accType,
			&line.BudgetAmount, &monthlyBudgetJSON, &monthlyActualsJSON,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		line.AccountType = domain.AccountType(accType)

		// parse monthly_budget
		line.MonthlyBudgets = make([]decimal.Decimal, 12)
		var rawBudget []string
		if err := json.Unmarshal(monthlyBudgetJSON, &rawBudget); err == nil && len(rawBudget) == 12 {
			for i, s := range rawBudget {
				if d, err := decimal.NewFromString(s); err == nil {
					line.MonthlyBudgets[i] = d
				}
			}
		} else {
			// تقسیم مساوی
			monthly := line.BudgetAmount.Div(decimal.NewFromInt(12))
			for i := 0; i < 12; i++ {
				line.MonthlyBudgets[i] = monthly
			}
		}

		// parse monthly_actuals
		line.MonthlyActuals = make([]decimal.Decimal, 12)
		var rawActuals []struct {
			M int    `json:"m"`
			A string `json:"a"`
		}
		if err := json.Unmarshal(monthlyActualsJSON, &rawActuals); err == nil {
			for _, a := range rawActuals {
				if a.M >= 1 && a.M <= 12 {
					if d, err := decimal.NewFromString(a.A); err == nil {
						line.MonthlyActuals[a.M-1] = d
					}
				}
			}
		}

		// محاسبه actual و variance
		for _, a := range line.MonthlyActuals {
			line.ActualAmount = line.ActualAmount.Add(a)
		}
		line.VarianceAmount = line.ActualAmount.Sub(line.BudgetAmount)
		if !line.BudgetAmount.IsZero() {
			line.VariancePercent = line.VarianceAmount.Div(line.BudgetAmount).Mul(decimal.NewFromInt(100))
		}

		report.Lines = append(report.Lines, line)
		report.TotalBudget = report.TotalBudget.Add(line.BudgetAmount)
		report.TotalActual = report.TotalActual.Add(line.ActualAmount)
	}
	report.TotalVariance = report.TotalActual.Sub(report.TotalBudget)

	return report, nil
}
