package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

type treasuryTxRepo struct{ db *pgxpool.Pool }

func NewTreasuryTxRepo(db *pgxpool.Pool) domain.TreasuryTransactionRepository {
	return &treasuryTxRepo{db: db}
}

const txCols = `id, tenant_id, fiscal_year_id, transaction_number, transaction_date,
	direction, method, account_type, cash_box_id, bank_account_id,
	amount, currency_code, counterparty_account_id,
	COALESCE(reference, ''), COALESCE(description, ''),
	cheque_id, sales_payment_id, purchase_payment_id, transfer_id,
	journal_entry_id, reversal_journal_entry_id,
	is_reconciled, reconciled_at, COALESCE(bank_statement_ref, ''),
	is_voided, voided_at, voided_by, COALESCE(void_reason, ''),
	created_at, created_by`

func (r *treasuryTxRepo) scan(row pgx.Row) (*domain.TreasuryTransaction, error) {
	t := &domain.TreasuryTransaction{}
	err := row.Scan(
		&t.ID, &t.TenantID, &t.FiscalYearID, &t.TransactionNumber, &t.TransactionDate,
		&t.Direction, &t.Method, &t.AccountType, &t.CashBoxID, &t.BankAccountID,
		&t.Amount, &t.CurrencyCode, &t.CounterpartyAccountID,
		&t.Reference, &t.Description,
		&t.ChequeID, &t.SalesPaymentID, &t.PurchasePaymentID, &t.TransferID,
		&t.JournalEntryID, &t.ReversalJournalEntryID,
		&t.IsReconciled, &t.ReconciledAt, &t.BankStatementRef,
		&t.IsVoided, &t.VoidedAt, &t.VoidedBy, &t.VoidReason,
		&t.CreatedAt, &t.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func nullableTx(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *treasuryTxRepo) Create(ctx context.Context, t *domain.TreasuryTransaction) error {
	row := r.db.QueryRow(ctx, `
		INSERT INTO treasury_transactions
		  (tenant_id, fiscal_year_id, transaction_number, transaction_date,
		   direction, method, account_type, cash_box_id, bank_account_id,
		   amount, currency_code, counterparty_account_id, reference, description,
		   cheque_id, sales_payment_id, purchase_payment_id, transfer_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING `+txCols,
		t.TenantID, t.FiscalYearID, t.TransactionNumber, t.TransactionDate,
		t.Direction, t.Method, t.AccountType, t.CashBoxID, t.BankAccountID,
		t.Amount, t.CurrencyCode, t.CounterpartyAccountID, nullableTx(t.Reference), nullableTx(t.Description),
		t.ChequeID, t.SalesPaymentID, t.PurchasePaymentID, t.TransferID, t.CreatedBy,
	)
	created, err := r.scan(row)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*t = *created
	return nil
}

func (r *treasuryTxRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.TreasuryTransaction, error) {
	row := r.db.QueryRow(ctx, `SELECT `+txCols+` FROM treasury_transactions WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	t, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("TREASURY_TX_NOT_FOUND", "تراکنش یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *treasuryTxRepo) List(ctx context.Context, f *domain.ListTreasuryTxFilter) ([]*domain.TreasuryTransaction, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 200 {
		f.PerPage = 50
	}
	where := []string{"tenant_id = $1"}
	args := []any{f.TenantID}
	argN := 2

	if f.FiscalYearID != nil {
		where = append(where, fmt.Sprintf("fiscal_year_id = $%d", argN))
		args = append(args, *f.FiscalYearID)
		argN++
	}
	if f.AccountType != nil {
		where = append(where, fmt.Sprintf("account_type = $%d", argN))
		args = append(args, *f.AccountType)
		argN++
	}
	if f.CashBoxID != nil {
		where = append(where, fmt.Sprintf("cash_box_id = $%d", argN))
		args = append(args, *f.CashBoxID)
		argN++
	}
	if f.BankAccountID != nil {
		where = append(where, fmt.Sprintf("bank_account_id = $%d", argN))
		args = append(args, *f.BankAccountID)
		argN++
	}
	if f.Direction != nil {
		where = append(where, fmt.Sprintf("direction = $%d", argN))
		args = append(args, *f.Direction)
		argN++
	}
	if f.Method != nil {
		where = append(where, fmt.Sprintf("method = $%d", argN))
		args = append(args, *f.Method)
		argN++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("transaction_date >= $%d", argN))
		args = append(args, *f.FromDate)
		argN++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("transaction_date <= $%d", argN))
		args = append(args, *f.ToDate)
		argN++
	}
	if f.IsReconciled != nil {
		where = append(where, fmt.Sprintf("is_reconciled = $%d", argN))
		args = append(args, *f.IsReconciled)
		argN++
	}
	if f.IsVoided != nil {
		where = append(where, fmt.Sprintf("is_voided = $%d", argN))
		args = append(args, *f.IsVoided)
		argN++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(reference ILIKE $%d OR description ILIKE $%d)", argN, argN))
		args = append(args, "%"+f.Search+"%")
		argN++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM treasury_transactions WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+txCols+` FROM treasury_transactions WHERE `+whereClause+
			` ORDER BY transaction_date DESC, transaction_number DESC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.TreasuryTransaction
	for rows.Next() {
		t, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}

	// نام حساب طرف مقابل را به‌صورت دسته‌ای resolve کن (یک کوئری)
	r.fillCounterpartyNames(ctx, f.TenantID, out)

	return out, total, nil
}

// fillCounterpartyNames — نام حساب طرف مقابل را برای فهرست تراکنش‌ها پر می‌کند
func (r *treasuryTxRepo) fillCounterpartyNames(ctx context.Context, tenantID uuid.UUID, txs []*domain.TreasuryTransaction) {
	idSet := map[uuid.UUID]bool{}
	for _, t := range txs {
		if t.CounterpartyAccountID != nil {
			idSet[*t.CounterpartyAccountID] = true
		}
	}
	if len(idSet) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	rows, err := r.db.Query(ctx,
		`SELECT id, name FROM ledger_accounts WHERE tenant_id=$1 AND id = ANY($2)`,
		tenantID, ids)
	if err != nil {
		return
	}
	defer rows.Close()
	names := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			names[id] = name
		}
	}
	for _, t := range txs {
		if t.CounterpartyAccountID != nil {
			t.CounterpartyName = names[*t.CounterpartyAccountID]
		}
	}
}

func (r *treasuryTxRepo) NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error) {
	var max int
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(transaction_number), 0) FROM treasury_transactions
		WHERE tenant_id=$1 AND fiscal_year_id=$2`, tenantID, fyID).Scan(&max)
	return max + 1, nil
}

func (r *treasuryTxRepo) MarkVoided(ctx context.Context, id, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE treasury_transactions
		SET is_voided=TRUE, voided_at=NOW(), voided_by=$1,
		    void_reason=$2, reversal_journal_entry_id=$3
		WHERE id=$4`,
		by, nullableTx(reason), reversalJournalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *treasuryTxRepo) MarkReconciled(ctx context.Context, id uuid.UUID, ref string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE treasury_transactions
		SET is_reconciled=TRUE, reconciled_at=NOW(), bank_statement_ref=$1 WHERE id=$2`,
		nullableTx(ref), id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *treasuryTxRepo) UnmarkReconciled(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE treasury_transactions
		SET is_reconciled=FALSE, reconciled_at=NULL, bank_statement_ref=NULL WHERE id=$1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *treasuryTxRepo) SetJournalEntry(ctx context.Context, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE treasury_transactions SET journal_entry_id=$1 WHERE id=$2`, journalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// MonthlyCashFlow — جمع ورودی/خروجی به‌تفکیک ماه میلادی (آخرین N ماه)
func (r *treasuryTxRepo) MonthlyCashFlow(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, months int,
) ([]domain.MonthlyCashFlowPoint, error) {
	if months <= 0 {
		months = 6
	}
	rows, err := r.db.Query(ctx, `
		SELECT
			EXTRACT(YEAR FROM transaction_date)::int AS y,
			EXTRACT(MONTH FROM transaction_date)::int AS m,
			COALESCE(SUM(CASE WHEN direction='in'  THEN amount ELSE 0 END), 0) AS inflow,
			COALESCE(SUM(CASE WHEN direction='out' THEN amount ELSE 0 END), 0) AS outflow
		FROM treasury_transactions
		WHERE tenant_id=$1 AND fiscal_year_id=$2 AND is_voided=false
		GROUP BY y, m
		ORDER BY y, m`, tenantID, fiscalYearID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.MonthlyCashFlowPoint{}
	for rows.Next() {
		var p domain.MonthlyCashFlowPoint
		if err := rows.Scan(&p.Year, &p.Month, &p.Inflow, &p.Outflow); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	// فقط آخرین N ماه
	if len(out) > months {
		out = out[len(out)-months:]
	}
	return out, nil
}

// MethodBreakdown — جمع مبالغ به‌تفکیک روش پرداخت برای یک جهت
func (r *treasuryTxRepo) MethodBreakdown(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID, direction domain.TreasuryDirection,
) ([]domain.MethodBreakdownPoint, error) {
	rows, err := r.db.Query(ctx, `
		SELECT method, COALESCE(SUM(amount),0) AS total, COUNT(*) AS cnt
		FROM treasury_transactions
		WHERE tenant_id=$1 AND fiscal_year_id=$2 AND direction=$3 AND is_voided=false
		GROUP BY method
		ORDER BY total DESC`, tenantID, fiscalYearID, string(direction))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.MethodBreakdownPoint{}
	for rows.Next() {
		var p domain.MethodBreakdownPoint
		var method string
		if err := rows.Scan(&method, &p.Amount, &p.Count); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		p.Method = domain.TreasuryMethod(method)
		out = append(out, p)
	}
	return out, nil
}
