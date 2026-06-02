package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type dashboardRepo struct{ db *pgxpool.Pool }

func NewDashboardRepo(db *pgxpool.Pool) domain.DashboardRepository {
	return &dashboardRepo{db: db}
}

// ════════════════════════════════════════════════════════════════
// KPIs
// ════════════════════════════════════════════════════════════════

// GetKPIs محاسبه همه KPIها در یک CTE بزرگ
//
// منطق:
//  1. درآمد YTD = sum(credit-debit) از revenue accounts
//  2. هزینه YTD = sum(debit-credit) از expense accounts
//  3. سود = درآمد - هزینه
//  4. نقد و بانک = sum(debit-credit) از حساب‌های is_cash=true
//  5. مطالبات = sum(debit balance) از asset accounts با floating subs مشتری
//  6. بدهی‌ها = sum(credit balance) از liability accounts با floating subs supplier
//  7. نسبت‌های مالی
func (r *dashboardRepo) GetKPIs(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, asOf time.Time,
) (*domain.DashboardKPIs, error) {
	k := &domain.DashboardKPIs{}

	// 1) درآمد و هزینه YTD
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN a.account_type = 'revenue' THEN jl.credit - jl.debit ELSE 0 END), 0) AS revenue,
			COALESCE(SUM(CASE WHEN a.account_type = 'expense' THEN jl.debit - jl.credit ELSE 0 END), 0) AS expense
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND je.entry_date <= $3
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type IN ('revenue', 'expense')`,
		tenantID, fiscalYearID, asOf,
	).Scan(&k.TotalRevenueYTD, &k.TotalExpenseYTD)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	k.NetProfitYTD = k.TotalRevenueYTD.Sub(k.TotalExpenseYTD)
	if !k.TotalRevenueYTD.IsZero() {
		k.ProfitMargin = k.NetProfitYTD.Div(k.TotalRevenueYTD).Mul(decimal.NewFromInt(100))
	}

	// 2) رشد نسبت به سال قبل (همان دوره)
	// asOf را یک سال عقب می‌بریم
	prevAsOf := asOf.AddDate(-1, 0, 0)
	prevFyStart := time.Date(asOf.Year()-1, asOf.Month(), 1, 0, 0, 0, 0, asOf.Location())
	// منطق ساده: همان بازه year-1 → year-1+11mo را در fiscal_years قبلی بگیر
	_ = prevFyStart

	var prevRevenue, prevExpense decimal.Decimal
	err = r.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN a.account_type = 'revenue' THEN jl.credit - jl.debit ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN a.account_type = 'expense' THEN jl.debit - jl.credit ELSE 0 END), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		JOIN fiscal_years fy ON fy.id = je.fiscal_year_id
		WHERE je.tenant_id = $1
		  AND je.entry_date <= $2
		  AND je.entry_date >= fy.start_date
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type IN ('revenue', 'expense')
		  AND fy.id != $3
		  AND fy.start_date < (SELECT start_date FROM fiscal_years WHERE id = $3)
		  AND fy.end_date >= $4
		ORDER BY fy.start_date DESC
		LIMIT 1`,
		tenantID, prevAsOf, fiscalYearID, prevAsOf.AddDate(0, -1, 0),
	).Scan(&prevRevenue, &prevExpense)
	if err == nil {
		if !prevRevenue.IsZero() {
			k.RevenueGrowthPct = k.TotalRevenueYTD.Sub(prevRevenue).Div(prevRevenue).Mul(decimal.NewFromInt(100))
		}
		if !prevExpense.IsZero() {
			k.ExpenseGrowthPct = k.TotalExpenseYTD.Sub(prevExpense).Div(prevExpense).Mul(decimal.NewFromInt(100))
		}
	}

	// 3) مانده نقد و بانک — حساب‌هایی با is_cash=true
	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.entry_date <= $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND COALESCE(a.is_cash, FALSE) = TRUE`,
		tenantID, asOf,
	).Scan(&k.CashAndBankBalance)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// 4) جمع مطالبات (دارایی‌هایی که floating_subs آن‌ها customer هستند)
	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(GREATEST(jl.debit - jl.credit, 0)), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		LEFT JOIN journal_line_dimensions jld ON jld.line_id = jl.id
		LEFT JOIN floating_subs fs ON fs.id = jld.floating_sub_id
		LEFT JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		WHERE je.tenant_id = $1
		  AND je.entry_date <= $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type = 'asset'
		  AND (dt.code = 'customer' OR (dt.code IS NULL AND a.name ILIKE '%مشتری%'))`,
		tenantID, asOf,
	).Scan(&k.TotalReceivables)
	if err != nil {
		// non-fatal
		k.TotalReceivables = decimal.Zero
	}

	// 5) جمع پرداختنی‌ها (بدهی به supplier)
	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(GREATEST(jl.credit - jl.debit, 0)), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		LEFT JOIN journal_line_dimensions jld ON jld.line_id = jl.id
		LEFT JOIN floating_subs fs ON fs.id = jld.floating_sub_id
		LEFT JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		WHERE je.tenant_id = $1
		  AND je.entry_date <= $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type = 'liability'
		  AND (dt.code = 'supplier' OR (dt.code IS NULL AND a.name ILIKE '%تامین%'))`,
		tenantID, asOf,
	).Scan(&k.TotalPayables)
	if err != nil {
		k.TotalPayables = decimal.Zero
	}

	// 6) نسبت‌های مالی — current/quick/debt
	type ratioData struct {
		CurrentAssets decimal.Decimal
		Inventory     decimal.Decimal
		CurrentLiabs  decimal.Decimal
		TotalAssets   decimal.Decimal
		TotalLiabs    decimal.Decimal
	}
	var rd ratioData
	err = r.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN a.account_type = 'asset' AND a.code LIKE '1%' THEN jl.debit - jl.credit ELSE 0 END), 0) AS current_assets,
			COALESCE(SUM(CASE WHEN a.code LIKE '107%' OR a.code LIKE '108%' THEN jl.debit - jl.credit ELSE 0 END), 0) AS inventory,
			COALESCE(SUM(CASE WHEN a.account_type = 'liability' AND a.code LIKE '2%' THEN jl.credit - jl.debit ELSE 0 END), 0) AS current_liabs,
			COALESCE(SUM(CASE WHEN a.account_type = 'asset' THEN jl.debit - jl.credit ELSE 0 END), 0) AS total_assets,
			COALESCE(SUM(CASE WHEN a.account_type = 'liability' THEN jl.credit - jl.debit ELSE 0 END), 0) AS total_liabs
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.entry_date <= $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL`,
		tenantID, asOf,
	).Scan(&rd.CurrentAssets, &rd.Inventory, &rd.CurrentLiabs, &rd.TotalAssets, &rd.TotalLiabs)
	if err == nil {
		if !rd.CurrentLiabs.IsZero() {
			k.CurrentRatio = rd.CurrentAssets.Div(rd.CurrentLiabs)
			k.QuickRatio = rd.CurrentAssets.Sub(rd.Inventory).Div(rd.CurrentLiabs)
		}
		if !rd.TotalAssets.IsZero() {
			k.DebtToAssetRatio = rd.TotalLiabs.Div(rd.TotalAssets).Mul(decimal.NewFromInt(100))
		}
	}

	// 7) شمارش حساب‌ها
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_accounts WHERE tenant_id=$1 AND deleted_at IS NULL`,
		tenantID,
	).Scan(&k.TotalAccountsCount)

	// 8) اسناد در حال تنظیم (draft + temp)
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM journal_entries
		 WHERE tenant_id=$1 AND fiscal_year_id=$2
		 AND status IN ('draft', 'temp') AND deleted_at IS NULL`,
		tenantID, fiscalYearID,
	).Scan(&k.OpenEntriesCount)

	// 9) تراکنش‌های بانک بدون تطبیق
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM bank_transactions
		 WHERE tenant_id=$1 AND match_status IN ('unmatched', 'partial')`,
		tenantID,
	).Scan(&k.UnreconciledTxCount)

	return k, nil
}

// ════════════════════════════════════════════════════════════════
// Monthly Revenue/Expense
// ════════════════════════════════════════════════════════════════

func (r *dashboardRepo) GetMonthlyRevenueExpense(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) ([]domain.MonthlyDataPoint, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			EXTRACT(YEAR FROM je.entry_date)::INT AS year,
			EXTRACT(MONTH FROM je.entry_date)::INT AS month_no,
			COALESCE(SUM(CASE WHEN a.account_type = 'revenue' THEN jl.credit - jl.debit ELSE 0 END), 0) AS revenue,
			COALESCE(SUM(CASE WHEN a.account_type = 'expense' THEN jl.debit - jl.credit ELSE 0 END), 0) AS expense
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type IN ('revenue', 'expense')
		GROUP BY year, month_no
		ORDER BY year, month_no`,
		tenantID, fiscalYearID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []domain.MonthlyDataPoint{}
	for rows.Next() {
		p := domain.MonthlyDataPoint{}
		if err := rows.Scan(&p.Year, &p.MonthNo, &p.Revenue, &p.Expense); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		p.NetFlow = p.Revenue.Sub(p.Expense)
		result = append(result, p)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Monthly Cash Balance
// ════════════════════════════════════════════════════════════════

func (r *dashboardRepo) GetMonthlyCashBalance(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) ([]domain.MonthlyDataPoint, error) {
	// منطق: برای هر ماه، مانده نقد و بانک در آخرین روز ماه
	// روش ساده: cumulative sum
	rows, err := r.db.Query(ctx, `
		WITH monthly_net AS (
			SELECT
				EXTRACT(YEAR FROM je.entry_date)::INT AS year,
				EXTRACT(MONTH FROM je.entry_date)::INT AS month_no,
				SUM(jl.debit - jl.credit) AS net
			FROM journal_lines jl
			JOIN journal_entries je ON je.id = jl.entry_id
			JOIN ledger_accounts a ON a.id = jl.account_id
			WHERE je.tenant_id = $1
			  AND je.fiscal_year_id = $2
			  AND je.status = 'final'
			  AND je.deleted_at IS NULL
			  AND COALESCE(a.is_cash, FALSE) = TRUE
			GROUP BY year, month_no
		)
		SELECT
			year, month_no, net,
			SUM(net) OVER (ORDER BY year, month_no) AS balance
		FROM monthly_net
		ORDER BY year, month_no`,
		tenantID, fiscalYearID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []domain.MonthlyDataPoint{}
	for rows.Next() {
		p := domain.MonthlyDataPoint{}
		if err := rows.Scan(&p.Year, &p.MonthNo, &p.NetFlow, &p.Balance); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, p)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Distributions
// ════════════════════════════════════════════════════════════════

func (r *dashboardRepo) getDistribution(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
	accountType string, limit int,
) ([]domain.DistributionItem, error) {
	if limit <= 0 {
		limit = 10
	}

	var sign string
	if accountType == "revenue" {
		sign = "jl.credit - jl.debit"
	} else {
		sign = "jl.debit - jl.credit"
	}

	rows, err := r.db.Query(ctx, `
		WITH amounts AS (
			SELECT
				a.id, a.code, a.name,
				SUM(`+sign+`) AS amount
			FROM journal_lines jl
			JOIN journal_entries je ON je.id = jl.entry_id
			JOIN ledger_accounts a ON a.id = jl.account_id
			WHERE je.tenant_id = $1
			  AND je.fiscal_year_id = $2
			  AND je.status = 'final'
			  AND je.deleted_at IS NULL
			  AND a.account_type = $3
			GROUP BY a.id, a.code, a.name
			HAVING SUM(`+sign+`) > 0
		),
		total AS (SELECT SUM(amount) AS sum FROM amounts)
		SELECT
			a.id, a.code, a.name, a.amount,
			CASE WHEN t.sum > 0 THEN (a.amount * 100 / t.sum) ELSE 0 END AS pct
		FROM amounts a CROSS JOIN total t
		ORDER BY a.amount DESC
		LIMIT $4`,
		tenantID, fiscalYearID, accountType, limit,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []domain.DistributionItem{}
	for rows.Next() {
		item := domain.DistributionItem{}
		if err := rows.Scan(
			&item.AccountID, &item.AccountCode, &item.AccountName,
			&item.Amount, &item.Percentage,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *dashboardRepo) GetExpenseDistribution(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, limit int,
) ([]domain.DistributionItem, error) {
	return r.getDistribution(ctx, tenantID, fiscalYearID, "expense", limit)
}

func (r *dashboardRepo) GetRevenueDistribution(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, limit int,
) ([]domain.DistributionItem, error) {
	return r.getDistribution(ctx, tenantID, fiscalYearID, "revenue", limit)
}

// ════════════════════════════════════════════════════════════════
// Top Receivables / Payables
// ════════════════════════════════════════════════════════════════

func (r *dashboardRepo) getTopEntities(
	ctx context.Context, tenantID uuid.UUID,
	dimensionTypeCode string, balanceType string, limit int,
) ([]domain.EntityBalance, error) {
	if limit <= 0 {
		limit = 5
	}

	// balanceType: 'debit' برای مطالبات، 'credit' برای پرداختنی‌ها
	var balanceExpr string
	if balanceType == "debit" {
		balanceExpr = "SUM(jl.debit - jl.credit)"
	} else {
		balanceExpr = "SUM(jl.credit - jl.debit)"
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			fs.id, fs.name, `+balanceExpr+` AS balance
		FROM floating_subs fs
		JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		JOIN journal_line_dimensions jld ON jld.floating_sub_id = fs.id
		JOIN journal_lines jl ON jl.id = jld.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE fs.tenant_id = $1
		  AND dt.code = $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		GROUP BY fs.id, fs.name
		HAVING `+balanceExpr+` > 0
		ORDER BY balance DESC
		LIMIT $3`,
		tenantID, dimensionTypeCode, limit,
	)
	if err != nil {
		// non-fatal — return empty
		return []domain.EntityBalance{}, nil
	}
	defer rows.Close()

	result := []domain.EntityBalance{}
	for rows.Next() {
		e := domain.EntityBalance{EntityType: dimensionTypeCode}
		if err := rows.Scan(&e.EntityID, &e.EntityName, &e.Balance); err != nil {
			continue
		}
		result = append(result, e)
	}
	return result, nil
}

func (r *dashboardRepo) GetTopReceivables(
	ctx context.Context, tenantID uuid.UUID, limit int,
) ([]domain.EntityBalance, error) {
	return r.getTopEntities(ctx, tenantID, "customer", "debit", limit)
}

func (r *dashboardRepo) GetTopPayables(
	ctx context.Context, tenantID uuid.UUID, limit int,
) ([]domain.EntityBalance, error) {
	return r.getTopEntities(ctx, tenantID, "supplier", "credit", limit)
}

// ════════════════════════════════════════════════════════════════
// Counts for alerts
// ════════════════════════════════════════════════════════════════

func (r *dashboardRepo) CountOpenJournalEntries(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM journal_entries
		 WHERE tenant_id=$1 AND fiscal_year_id=$2
		 AND status IN ('draft', 'temp') AND deleted_at IS NULL`,
		tenantID, fiscalYearID,
	).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

func (r *dashboardRepo) CountUnreconciledBankTx(
	ctx context.Context, tenantID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM bank_transactions
		 WHERE tenant_id=$1 AND match_status IN ('unmatched', 'partial')`,
		tenantID,
	).Scan(&n)
	if err != nil {
		return 0, nil // non-fatal
	}
	return n, nil
}

func (r *dashboardRepo) CountBudgetOverruns(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		WITH budgets AS (
			SELECT ab.account_id, ab.annual_budget, a.account_type
			FROM account_budgets ab
			JOIN ledger_accounts a ON a.id = ab.account_id
			WHERE ab.tenant_id = $1 AND ab.fiscal_year_id = $2
		),
		actuals AS (
			SELECT a.id AS account_id,
				CASE WHEN a.account_type = 'expense' THEN SUM(jl.debit - jl.credit) ELSE 0 END AS amount
			FROM journal_lines jl
			JOIN journal_entries je ON je.id = jl.entry_id
			JOIN ledger_accounts a ON a.id = jl.account_id
			WHERE je.tenant_id = $1 AND je.fiscal_year_id = $2
			  AND je.status = 'final' AND je.deleted_at IS NULL
			  AND a.account_type = 'expense'
			GROUP BY a.id, a.account_type
		)
		SELECT COUNT(*)
		FROM budgets b
		JOIN actuals ac ON ac.account_id = b.account_id
		WHERE b.account_type = 'expense' AND ac.amount > b.annual_budget`,
		tenantID, fiscalYearID,
	).Scan(&n)
	if err != nil {
		return 0, nil
	}
	return n, nil
}

func (r *dashboardRepo) CountPendingAdjustments(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM adjusting_entries
		 WHERE tenant_id=$1 AND fiscal_year_id=$2 AND status='pending'`,
		tenantID, fiscalYearID,
	).Scan(&n)
	if err != nil {
		return 0, nil
	}
	return n, nil
}
