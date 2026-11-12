package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type reportRepo struct{ db *pgxpool.Pool }

func NewReportRepo(db *pgxpool.Pool) domain.ReportRepository {
	return &reportRepo{db: db}
}

// ── Helpers ──────────────────────────────────────────────────────

// statusFilter SQL condition برای فیلتر کردن status اسناد
// final → فقط final
// final+temp → final و temp
// همه → بدون فیلتر (شامل draft هم)
func statusFilter(includeNonFinal bool) string {
	if includeNonFinal {
		return "je.status IN ('temp', 'final') AND je.deleted_at IS NULL"
	}
	return "je.status = 'final' AND je.deleted_at IS NULL"
}

// ── AccountBalances — برای Trial Balance ─────────────────────────

func (r *reportRepo) AccountBalances(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID *uuid.UUID,
) ([]*domain.TrialBalanceRow, error) {
	// approach:
	// 1. fetch all accounts (with optional filter on id)
	// 2. for each, calculate opening (before from_date) and period (in range)
	// عمدتاً همه را در یک کوئری CTE می‌گیریم
	//
	// منطق: opening = sum(debit/credit) for all lines with je.entry_date < from_date
	//         period  = sum(debit/credit) for all lines with from_date <= je.entry_date <= to_date

	statusCond := statusFilter(filter.IncludeNonFinal)

	// تعیین بازه‌ی period
	fromDate := time.Time{}
	toDate := time.Now()
	if filter.FromDate != nil {
		fromDate = *filter.FromDate
	}
	if filter.ToDate != nil {
		toDate = *filter.ToDate
	}

	accFilter := ""
	args := []any{filter.TenantID, filter.FiscalYearID, fromDate, toDate}
	i := 5
	if accountID != nil {
		accFilter = fmt.Sprintf(" AND a.id = $%d", i)
		args = append(args, *accountID)
		i++
	}
	// بازه‌ی شماره سند فقط روی گردش دوره اعمال می‌شود (مانده‌ی اول دوره همه‌ی سندهای قبل را می‌خواهد)
	docCond := ""
	if filter.FromDocNumber > 0 {
		docCond += fmt.Sprintf(" AND je.document_number >= $%d", i)
		args = append(args, filter.FromDocNumber)
		i++
	}
	if filter.ToDocNumber > 0 {
		docCond += fmt.Sprintf(" AND je.document_number <= $%d", i)
		args = append(args, filter.ToDocNumber)
		i++
	}

	query := fmt.Sprintf(`
		WITH balance_calc AS (
			SELECT
				a.id, a.code, a.name, a.account_type, a.path, a.level,
				COALESCE(SUM(CASE WHEN je.entry_date < $3 THEN jl.debit ELSE 0 END), 0) AS opening_debit,
				COALESCE(SUM(CASE WHEN je.entry_date < $3 THEN jl.credit ELSE 0 END), 0) AS opening_credit,
				COALESCE(SUM(CASE WHEN je.entry_date >= $3 AND je.entry_date <= $4%[3]s THEN jl.debit ELSE 0 END), 0) AS period_debit,
				COALESCE(SUM(CASE WHEN je.entry_date >= $3 AND je.entry_date <= $4%[3]s THEN jl.credit ELSE 0 END), 0) AS period_credit
			FROM ledger_accounts a
			LEFT JOIN journal_lines jl ON jl.account_id = a.id
			LEFT JOIN journal_entries je ON je.id = jl.entry_id
				AND je.tenant_id = $1
				AND je.fiscal_year_id = $2
				AND %[1]s
			WHERE a.tenant_id = $1
			  AND a.is_postable = true
			  %[2]s
			GROUP BY a.id, a.code, a.name, a.account_type, a.path, a.level
		)
		SELECT id, code, name, account_type, path, level,
			opening_debit, opening_credit,
			period_debit, period_credit
		FROM balance_calc
		ORDER BY code`,
		statusCond, accFilter, docCond)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query account balances: %w", err))
	}
	defer rows.Close()

	results := []*domain.TrialBalanceRow{}
	for rows.Next() {
		tr := &domain.TrialBalanceRow{}
		err := rows.Scan(
			&tr.AccountID, &tr.AccountCode, &tr.AccountName, &tr.AccountType,
			&tr.AccountPath, &tr.AccountLevel,
			&tr.OpeningDebit, &tr.OpeningCredit,
			&tr.PeriodDebit, &tr.PeriodCredit,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		// گردش تجمعی تا پایان دوره
		tr.ClosingDebit = tr.OpeningDebit.Add(tr.PeriodDebit)
		tr.ClosingCredit = tr.OpeningCredit.Add(tr.PeriodCredit)
		// مانده‌های خالص (اصل حسابداری: مانده = تفاوت طرفین)
		tr.ComputeBalances()
		results = append(results, tr)
	}
	return results, nil
}

// ── AccountsMeta — اطلاعات همه‌ی حساب‌ها برای تجمیع تراز ──────────

func (r *reportRepo) AccountsMeta(
	ctx context.Context,
	tenantID uuid.UUID,
) (map[string]domain.AccountMeta, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, name, account_type, level
		FROM ledger_accounts
		WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := make(map[string]domain.AccountMeta)
	for rows.Next() {
		var m domain.AccountMeta
		if err := rows.Scan(&m.Code, &m.Name, &m.AccountType, &m.Level); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out[m.Code] = m
	}
	return out, nil
}

// ── GeneralLedgerLines ───────────────────────────────────────────

func (r *reportRepo) GeneralLedgerLines(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID uuid.UUID,
) ([]*domain.GeneralLedgerRow, error) {
	statusCond := statusFilter(filter.IncludeNonFinal)
	args := []any{filter.TenantID, filter.FiscalYearID, accountID}
	dateFilter := ""
	i := 4
	if filter.FromDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date >= $%d", i)
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date <= $%d", i)
		args = append(args, *filter.ToDate)
		i++
	}
	// بازه‌ی شماره سند (در کنار بازه‌ی تاریخ)
	if filter.FromDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number >= $%d", i)
		args = append(args, filter.FromDocNumber)
		i++
	}
	if filter.ToDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number <= $%d", i)
		args = append(args, filter.ToDocNumber)
		i++
	}

	query := fmt.Sprintf(`WITH RECURSIVE selected_accounts AS (
		SELECT id FROM ledger_accounts WHERE id=$3 AND tenant_id=$1
		UNION ALL
		SELECT a.id FROM ledger_accounts a
		JOIN selected_accounts p ON a.parent_id=p.id
		WHERE a.tenant_id=$1
	)
		SELECT
			je.id, je.document_number, je.journal_number,
			je.entry_date, je.description,
			COALESCE(jl.description, ''),
			jl.debit, jl.credit
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE jl.account_id IN (SELECT id FROM selected_accounts)
		  AND je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND %s
		  %s
		ORDER BY je.entry_date, je.document_number, jl.line_no%s`,
		statusCond, dateFilter, pageClause(filter.Limit, filter.Offset, &args, &i))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query general ledger: %w", err))
	}
	defer rows.Close()

	results := []*domain.GeneralLedgerRow{}
	// running balance محاسبه می‌شود
	running := decimal.Zero
	for rows.Next() {
		row := &domain.GeneralLedgerRow{}
		err := rows.Scan(
			&row.EntryID, &row.DocumentNumber, &row.JournalNumber,
			&row.EntryDate, &row.EntryDescription, &row.LineDescription,
			&row.Debit, &row.Credit,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		running = running.Add(row.Debit).Sub(row.Credit)
		row.RunningBalance = running
		results = append(results, row)
	}
	return results, nil
}

// ── SubsidiaryLedgerLines ────────────────────────────────────────

func (r *reportRepo) SubsidiaryLedgerLines(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID uuid.UUID,
	tafsiliType *int16, // خالی = همه‌ی انواع
) (map[string]*domain.SubsidiaryLedgerGroup, error) {
	statusCond := statusFilter(filter.IncludeNonFinal)
	args := []any{filter.TenantID, filter.FiscalYearID, accountID, tafsiliType}
	dateFilter := ""
	i := 5
	if filter.FromDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date >= $%d", i)
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date <= $%d", i)
		args = append(args, *filter.ToDate)
		i++
	}
	// بازه‌ی شماره سند (در کنار بازه‌ی تاریخ)
	if filter.FromDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number >= $%d", i)
		args = append(args, filter.FromDocNumber)
		i++
	}
	if filter.ToDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number <= $%d", i)
		args = append(args, filter.ToDocNumber)
		i++
	}

	// ردیف‌های این معین به تفکیک تفصیلی؛ ردیفِ چندتفصیلی زیر هر تفصیلی‌اش می‌آید
	query := fmt.Sprintf(`
		SELECT
			jlt.tafsili_id, t.code, t.name,
			je.id, je.document_number, je.journal_number,
			je.entry_date, je.description, COALESCE(jl.description, ''),
			jl.debit, jl.credit
		FROM journal_line_tafsilis jlt
		JOIN journal_lines jl ON jl.id = jlt.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
		WHERE jl.account_id = $3
		  AND ($4::smallint IS NULL OR t.type_id = $4::smallint)
		  AND je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND %s
		  %s
		ORDER BY t.code, je.entry_date, je.document_number%s`,
		statusCond, dateFilter, pageClause(filter.Limit, filter.Offset, &args, &i))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query subsidiary ledger: %w", err))
	}
	defer rows.Close()

	groups := map[string]*domain.SubsidiaryLedgerGroup{}
	// running balance per group
	runnings := map[string]decimal.Decimal{}
	for rows.Next() {
		var subID uuid.UUID
		var subCode, subName string
		row := &domain.SubsidiaryLedgerRow{}
		err := rows.Scan(
			&subID, &subCode, &subName,
			&row.EntryID, &row.DocumentNumber, &row.JournalNumber,
			&row.EntryDate, &row.EntryDescription, &row.LineDescription,
			&row.Debit, &row.Credit,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}

		key := subID.String()
		group, ok := groups[key]
		if !ok {
			group = &domain.SubsidiaryLedgerGroup{
				GroupKey:   key,
				GroupLabel: subCode + " — " + subName,
				Rows:       []*domain.SubsidiaryLedgerRow{},
			}
			groups[key] = group
			runnings[key] = decimal.Zero
		}

		runnings[key] = runnings[key].Add(row.Debit).Sub(row.Credit)
		row.RunningBalance = runnings[key]
		group.Rows = append(group.Rows, row)
		group.TotalDebit = group.TotalDebit.Add(row.Debit)
		group.TotalCredit = group.TotalCredit.Add(row.Credit)
		group.ClosingBalance = runnings[key]
	}

	return groups, nil
}

// ── JournalLedgerEntries ─────────────────────────────────────────

func (r *reportRepo) JournalLedgerEntries(
	ctx context.Context,
	filter domain.ReportFilter,
) ([]*domain.JournalLedgerRow, error) {
	statusCond := statusFilter(filter.IncludeNonFinal)
	args := []any{filter.TenantID, filter.FiscalYearID}
	dateFilter := ""
	i := 3
	if filter.FromDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date >= $%d", i)
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date <= $%d", i)
		args = append(args, *filter.ToDate)
		i++
	}
	// بازه‌ی شماره سند (در کنار بازه‌ی تاریخ)
	if filter.FromDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number >= $%d", i)
		args = append(args, filter.FromDocNumber)
		i++
	}
	if filter.ToDocNumber > 0 {
		dateFilter += fmt.Sprintf(" AND je.document_number <= $%d", i)
		args = append(args, filter.ToDocNumber)
		i++
	}

	// مرحله ۱: گرفتن همه entries
	headerQuery := fmt.Sprintf(`
		SELECT je.id, je.document_number, je.journal_number,
			je.entry_date, je.description, je.status,
			je.total_debit, je.total_credit
		FROM journal_entries je
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND %s
		  %s
		ORDER BY je.entry_date, je.document_number%s`,
		statusCond, dateFilter, pageClause(filter.Limit, filter.Offset, &args, &i))

	rows, err := r.db.Query(ctx, headerQuery, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query journal ledger headers: %w", err))
	}
	defer rows.Close()

	entries := []*domain.JournalLedgerRow{}
	entryMap := map[uuid.UUID]*domain.JournalLedgerRow{}
	entryIDs := []uuid.UUID{}
	for rows.Next() {
		e := &domain.JournalLedgerRow{Lines: []*domain.JournalLedgerLine{}}
		err := rows.Scan(
			&e.EntryID, &e.DocumentNumber, &e.JournalNumber,
			&e.EntryDate, &e.Description, &e.Status,
			&e.TotalDebit, &e.TotalCredit,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		entries = append(entries, e)
		entryMap[e.EntryID] = e
		entryIDs = append(entryIDs, e.EntryID)
	}

	if len(entryIDs) == 0 {
		return entries, nil
	}

	// مرحله ۲: گرفتن همه lines (با dimensions به صورت aggregated string)
	lineQuery := `
		SELECT
			jl.entry_id, jl.line_no, a.code, a.name, COALESCE(jl.description, ''),
			jl.debit, jl.credit,
			COALESCE(
				STRING_AGG(a.code || '-' || t.code || ' ' || t.name, '، ' ORDER BY jlt.sort_order),
				''
			) AS dimensions_label
		FROM journal_lines jl
		JOIN ledger_accounts a ON a.id = jl.account_id
		LEFT JOIN journal_line_tafsilis jlt ON jlt.line_id = jl.id
		LEFT JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
		WHERE jl.entry_id = ANY($1)
		GROUP BY jl.id, jl.entry_id, jl.line_no, a.code, a.name, jl.description, jl.debit, jl.credit
		ORDER BY jl.entry_id, jl.line_no`

	lineRows, err := r.db.Query(ctx, lineQuery, entryIDs)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query journal ledger lines: %w", err))
	}
	defer lineRows.Close()

	for lineRows.Next() {
		var entryID uuid.UUID
		ll := &domain.JournalLedgerLine{}
		err := lineRows.Scan(
			&entryID, &ll.LineNo, &ll.AccountCode, &ll.AccountName,
			&ll.Description, &ll.Debit, &ll.Credit, &ll.DimensionsLabel,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if e, ok := entryMap[entryID]; ok {
			e.Lines = append(e.Lines, ll)
		}
	}

	return entries, nil
}

// ── OpeningBalance ───────────────────────────────────────────────

func (r *reportRepo) OpeningBalance(
	ctx context.Context,
	tenantID, fyID, accountID uuid.UUID,
	beforeDate time.Time,
) (decimal.Decimal, decimal.Decimal, error) {
	// همه ردیف‌های final قبل از beforeDate
	var debit, credit decimal.Decimal
	err := r.db.QueryRow(ctx, `WITH RECURSIVE selected_accounts AS (
			SELECT id FROM ledger_accounts WHERE id=$1 AND tenant_id=$2
			UNION ALL
			SELECT a.id FROM ledger_accounts a
			JOIN selected_accounts p ON a.parent_id=p.id
			WHERE a.tenant_id=$2
		)
		SELECT COALESCE(SUM(jl.debit), 0), COALESCE(SUM(jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE jl.account_id IN (SELECT id FROM selected_accounts)
		  AND je.tenant_id = $2
		  AND je.fiscal_year_id = $3
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND je.entry_date < $4`,
		accountID, tenantID, fyID, beforeDate,
	).Scan(&debit, &credit)
	if err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return debit, credit, nil
}

// silence import
var _ = strings.Builder{}

// pageClause — اگر limit>0 باشد، " LIMIT $n OFFSET $m" برمی‌گرداند و args را گسترش می‌دهد.
// برای گزارش‌های سنگین؛ بدون limit رفتار قبلی (همه‌ی ردیف‌ها) حفظ می‌شود.
func pageClause(limit, offset int, args *[]any, i *int) string {
	if limit <= 0 {
		return ""
	}
	if offset < 0 {
		offset = 0
	}
	clause := fmt.Sprintf(" LIMIT $%d OFFSET $%d", *i, *i+1)
	*args = append(*args, limit, offset)
	*i += 2
	return clause
}

// ── تراز تفصیلی شناور ───────────────────────────────────────────

func (r *reportRepo) FloatingTrialBalance(
	ctx context.Context,
	filter domain.ReportFilter,
	tafsiliType *int16, // خالی = همه‌ی انواع
	accountID *uuid.UUID,
) ([]*domain.FloatingTrialBalanceRow, error) {
	statusCond := statusFilter(filter.IncludeNonFinal)

	fromDate := time.Time{}
	toDate := time.Now()
	if filter.FromDate != nil {
		fromDate = *filter.FromDate
	}
	if filter.ToDate != nil {
		toDate = *filter.ToDate
	}

	args := []any{filter.TenantID, filter.FiscalYearID, tafsiliType, fromDate, toDate}
	i := 6
	accCond := ""
	if accountID != nil {
		accCond = fmt.Sprintf(" AND jl.account_id = $%d", i)
		args = append(args, *accountID)
		i++
	}
	// فیلتر شماره سند فقط روی گردش دوره
	docCond := ""
	if filter.FromDocNumber > 0 {
		docCond += fmt.Sprintf(" AND je.document_number >= $%d", i)
		args = append(args, filter.FromDocNumber)
		i++
	}
	if filter.ToDocNumber > 0 {
		docCond += fmt.Sprintf(" AND je.document_number <= $%d", i)
		args = append(args, filter.ToDocNumber)
		i++
	}

	query := fmt.Sprintf(`
		SELECT t.id, t.code, t.name,
		       COALESCE(SUM(CASE WHEN je.entry_date < $4 THEN jl.debit ELSE 0 END), 0)  AS opening_debit,
		       COALESCE(SUM(CASE WHEN je.entry_date < $4 THEN jl.credit ELSE 0 END), 0) AS opening_credit,
		       COALESCE(SUM(CASE WHEN je.entry_date >= $4 AND je.entry_date <= $5%[3]s THEN jl.debit ELSE 0 END), 0)  AS period_debit,
		       COALESCE(SUM(CASE WHEN je.entry_date >= $4 AND je.entry_date <= $5%[3]s THEN jl.credit ELSE 0 END), 0) AS period_credit
		FROM journal_line_tafsilis jlt
		JOIN journal_lines jl ON jl.id = jlt.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND ($3::smallint IS NULL OR t.type_id = $3::smallint)
		  AND %[1]s
		  %[2]s
		GROUP BY t.id, t.code, t.name
		ORDER BY t.code`,
		statusCond, accCond, docCond)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query floating trial balance: %w", err))
	}
	defer rows.Close()

	out := []*domain.FloatingTrialBalanceRow{}
	for rows.Next() {
		row := &domain.FloatingTrialBalanceRow{}
		if err := rows.Scan(
			&row.FloatingSubID, &row.FloatingSubCode, &row.FloatingSubName,
			&row.OpeningDebit, &row.OpeningCredit, &row.PeriodDebit, &row.PeriodCredit,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		row.ComputeBalances()
		out = append(out, row)
	}
	return out, nil
}

// ── سن مطالبات: ردیف‌های خام ─────────────────────────────────────

func (r *reportRepo) AgingItems(
	ctx context.Context,
	tenantID, fiscalYearID, accountID uuid.UUID,
	tafsiliType *int16, // خالی = همه‌ی انواع
	asOf time.Time,
	includeNonFinal bool,
) ([]*domain.AgingOpenItem, error) {
	statusCond := statusFilter(includeNonFinal)
	query := fmt.Sprintf(`
		SELECT t.id, t.code, t.name, je.entry_date, jl.debit, jl.credit
		FROM journal_line_tafsilis jlt
		JOIN journal_lines jl ON jl.id = jlt.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND jl.account_id = $3
		  AND ($4::smallint IS NULL OR t.type_id = $4::smallint)
		  AND je.entry_date <= $5
		  AND %s
		ORDER BY t.code, je.entry_date, je.document_number`, statusCond)

	rows, err := r.db.Query(ctx, query, tenantID, fiscalYearID, accountID, tafsiliType, asOf)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query aging items: %w", err))
	}
	defer rows.Close()

	out := []*domain.AgingOpenItem{}
	for rows.Next() {
		it := &domain.AgingOpenItem{}
		if err := rows.Scan(&it.FloatingSubID, &it.FloatingSubCode, &it.FloatingSubName, &it.EntryDate, &it.Debit, &it.Credit); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, it)
	}
	return out, nil
}

// ── توابع موجود در مخزن (حفظ‌شده در merge) ──────────────────────

// JournalLedgerStream یک کوئری واحد JOIN را پیمایش می‌کند و برای هر سندِ کامل
// yield را صدا می‌زند. چون خروجی بر اساس (تاریخ، شماره سند، شماره ردیف) مرتب است،
// وقتی entry_id عوض شد، سند قبلی کامل شده و yield می‌شود. حافظه ثابت می‌ماند.
func (r *reportRepo) JournalLedgerStream(
	ctx context.Context,
	filter domain.ReportFilter,
	yield func(*domain.JournalLedgerRow) error,
) error {
	statusCond := statusFilter(filter.IncludeNonFinal)
	args := []any{filter.TenantID, filter.FiscalYearID}
	dateFilter := ""
	i := 3
	if filter.FromDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date >= $%d", i)
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date <= $%d", i)
		args = append(args, *filter.ToDate)
		i++
	}

	query := fmt.Sprintf(`
		SELECT
			je.id, je.document_number, je.journal_number,
			je.entry_date, je.description, je.status,
			je.total_debit, je.total_credit,
			jl.line_no, a.code, a.name, COALESCE(jl.description, ''),
			jl.debit, jl.credit,
			COALESCE(
				STRING_AGG(a.code || '-' || t.code || ' ' || t.name, '، ' ORDER BY jlt.sort_order),
				''
			) AS dimensions_label
		FROM journal_entries je
		JOIN journal_lines jl ON jl.entry_id = je.id
		JOIN ledger_accounts a ON a.id = jl.account_id
		LEFT JOIN journal_line_tafsilis jlt ON jlt.line_id = jl.id
		LEFT JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND %s
		  %s
		GROUP BY je.id, je.document_number, je.journal_number, je.entry_date,
			je.description, je.status, je.total_debit, je.total_credit,
			jl.id, jl.line_no, a.code, a.name, jl.description, jl.debit, jl.credit
		ORDER BY je.entry_date, je.document_number, jl.line_no`,
		statusCond, dateFilter)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("stream journal ledger: %w", err))
	}
	defer rows.Close()

	var current *domain.JournalLedgerRow
	for rows.Next() {
		var entryID uuid.UUID
		var docNo int
		var journalNo *int
		var entryDate time.Time
		var desc string
		var status domain.JournalStatus
		var totalDebit, totalCredit decimal.Decimal
		ll := &domain.JournalLedgerLine{}
		if err := rows.Scan(
			&entryID, &docNo, &journalNo, &entryDate, &desc, &status,
			&totalDebit, &totalCredit,
			&ll.LineNo, &ll.AccountCode, &ll.AccountName, &ll.Description,
			&ll.Debit, &ll.Credit, &ll.DimensionsLabel,
		); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}

		if current == nil || current.EntryID != entryID {
			if current != nil {
				if err := yield(current); err != nil {
					return err
				}
			}
			current = &domain.JournalLedgerRow{
				EntryID:        entryID,
				DocumentNumber: docNo,
				JournalNumber:  journalNo,
				EntryDate:      entryDate,
				Description:    desc,
				Status:         status,
				TotalDebit:     totalDebit,
				TotalCredit:    totalCredit,
				Lines:          []*domain.JournalLedgerLine{},
			}
		}
		current.Lines = append(current.Lines, ll)
	}
	if err := rows.Err(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if current != nil {
		if err := yield(current); err != nil {
			return err
		}
	}
	return nil
}

// FloatingSubLedgerLines کارت حساب یک تفصیل شناور: همه آرتیکل‌هایی که به این
// تفصیل اشاره دارند، در همه سرفصل‌ها، با مانده در حال گردش.
func (r *reportRepo) FloatingSubLedgerLines(
	ctx context.Context,
	filter domain.ReportFilter,
	floatingSubID uuid.UUID,
) (*domain.FloatingSubLedgerReport, error) {
	report := &domain.FloatingSubLedgerReport{
		FloatingSubID: floatingSubID,
		Rows:          []*domain.FloatingSubLedgerRow{},
	}

	// مانده ابتدای دوره: مجموع final قبل از from_date (اگر بازه شروع تعیین شده باشد)
	if filter.FromDate != nil {
		var d, c decimal.Decimal
		err := r.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.debit), 0), COALESCE(SUM(jl.credit), 0)
			FROM journal_line_tafsilis jlt
			JOIN journal_lines jl ON jl.id = jlt.line_id
			JOIN journal_entries je ON je.id = jl.entry_id
			WHERE jlt.tafsili_id = $1
			  AND je.tenant_id = $2
			  AND je.fiscal_year_id = $3
			  AND je.status = 'final'
			  AND je.deleted_at IS NULL
			  AND je.entry_date < $4`,
			floatingSubID, filter.TenantID, filter.FiscalYearID, *filter.FromDate,
		).Scan(&d, &c)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		report.OpeningBalance = d.Sub(c)
	}

	statusCond := statusFilter(filter.IncludeNonFinal)
	args := []any{floatingSubID, filter.TenantID, filter.FiscalYearID}
	dateFilter := ""
	i := 4
	if filter.FromDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date >= $%d", i)
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		dateFilter += fmt.Sprintf(" AND je.entry_date <= $%d", i)
		args = append(args, *filter.ToDate)
		i++
	}

	query := fmt.Sprintf(`
		SELECT
			je.id, je.document_number, je.journal_number,
			je.entry_date, je.description, COALESCE(jl.description, ''),
			a.code, a.name, jl.debit, jl.credit
		FROM journal_line_tafsilis jlt
		JOIN journal_lines jl ON jl.id = jlt.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE jlt.tafsili_id = $1
		  AND je.tenant_id = $2
		  AND je.fiscal_year_id = $3
		  AND %s
		  %s
		ORDER BY je.entry_date, je.document_number, jl.line_no`,
		statusCond, dateFilter)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("query floating sub ledger: %w", err))
	}
	defer rows.Close()

	running := report.OpeningBalance
	for rows.Next() {
		row := &domain.FloatingSubLedgerRow{}
		if err := rows.Scan(
			&row.EntryID, &row.DocumentNumber, &row.JournalNumber,
			&row.EntryDate, &row.EntryDescription, &row.LineDescription,
			&row.AccountCode, &row.AccountName, &row.Debit, &row.Credit,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		running = running.Add(row.Debit).Sub(row.Credit)
		row.RunningBalance = running
		report.Rows = append(report.Rows, row)
		report.TotalDebit = report.TotalDebit.Add(row.Debit)
		report.TotalCredit = report.TotalCredit.Add(row.Credit)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	report.ClosingBalance = running
	return report, nil
}

// CarryForwardBalances — مانده‌ی هر «حساب + ترکیب تفصیلی» تا پایان سال.
// ترکیب تفصیلی‌های هر ردیف با شناسه‌ی مرتب گروه‌بندی می‌شود، پس ردیف‌هایی
// با همان مجموعه تفصیلی (به هر ترتیبی ثبت شده باشند) یک گروه‌اند.
func (r *reportRepo) CarryForwardBalances(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, asOf time.Time,
) ([]*domain.CarryForwardRow, error) {
	rows, err := r.db.Query(ctx, `
		WITH lt AS (
			SELECT jlt.line_id,
			       array_agg(jlt.tafsili_id ORDER BY jlt.tafsili_id)                AS ids,
			       string_agg(t.code || ' ' || t.name, '، ' ORDER BY jlt.tafsili_id) AS label
			  FROM journal_line_tafsilis jlt
			  JOIN tafsili_accounts t ON t.id = jlt.tafsili_id
			 GROUP BY jlt.line_id
		)
		SELECT a.id, a.code, a.name, a.account_type,
		       COALESCE(lt.ids, '{}'::uuid[]), COALESCE(lt.label, ''),
		       SUM(jl.debit) - SUM(jl.credit) AS net
		  FROM journal_lines jl
		  JOIN journal_entries je ON je.id = jl.entry_id
		  JOIN ledger_accounts a ON a.id = jl.account_id
		  LEFT JOIN lt ON lt.line_id = jl.id
		 WHERE je.tenant_id = $1 AND je.fiscal_year_id = $2
		   AND je.status = 'final' AND je.deleted_at IS NULL
		   AND je.entry_date <= $3
		 GROUP BY a.id, a.code, a.name, a.account_type, lt.ids, lt.label
		HAVING SUM(jl.debit) <> SUM(jl.credit)
		 ORDER BY a.code, lt.label`, tenantID, fiscalYearID, asOf)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("carry forward balances: %w", err))
	}
	defer rows.Close()
	out := []*domain.CarryForwardRow{}
	for rows.Next() {
		row := &domain.CarryForwardRow{}
		if err := rows.Scan(&row.AccountID, &row.AccountCode, &row.AccountName, &row.AccountType,
			&row.TafsiliIDs, &row.TafsiliLabel, &row.Net); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
