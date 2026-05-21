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
	"github.com/saas-accounting/backend/internal/treasury/domain"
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
	return out, total, nil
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
