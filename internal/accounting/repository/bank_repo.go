package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type bankRepo struct{ db *pgxpool.Pool }

func NewBankRepo(db *pgxpool.Pool) domain.BankRepository {
	return &bankRepo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Bank Accounts
// ════════════════════════════════════════════════════════════════

const bankAccCols = `
	ba.id, ba.tenant_id, ba.ledger_account_id, ba.bank_name, COALESCE(ba.branch_name,''),
	ba.account_number, COALESCE(ba.iban,''), COALESCE(ba.card_number,''),
	ba.currency_code, ba.is_active, ba.opening_balance,
	COALESCE(ba.notes,''), ba.created_at, ba.updated_at,
	a.code, a.name
`

func scanBankAccount(row pgx.Row) (*domain.BankAccount, error) {
	a := &domain.BankAccount{}
	err := row.Scan(
		&a.ID, &a.TenantID, &a.LedgerAccountID, &a.BankName, &a.BranchName,
		&a.AccountNumber, &a.IBAN, &a.CardNumber,
		&a.CurrencyCode, &a.IsActive, &a.OpeningBalance,
		&a.Notes, &a.CreatedAt, &a.UpdatedAt,
		&a.LedgerAccountCode, &a.LedgerAccountName,
	)
	return a, err
}

func (r *bankRepo) CreateAccount(
	ctx context.Context, in *domain.CreateBankAccountInput,
) (*domain.BankAccount, error) {
	cur := in.CurrencyCode
	if cur == "" {
		cur = "IRR"
	}
	// ستون‌های code و name (مشترک با ماژول خزانه‌داری) NOT NULL هستند ولی این فرم
	// آن‌ها را نمی‌گیرد: کد = شماره‌ی ترتیبی بعدی در شرکت، نام = «بانک - شماره حساب».
	name := strings.TrimSpace(in.BankName + " - " + in.AccountNumber)
	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO bank_accounts
			  (tenant_id, code, name, ledger_account_id, bank_name, branch_name, account_number,
			   iban, card_number, currency_code, opening_balance, notes)
			VALUES ($1,
			  (SELECT LPAD((COALESCE(MAX(CAST(NULLIF(REGEXP_REPLACE(code, '\D', '', 'g'), '') AS BIGINT)), 0) + 1)::text, 3, '0')
			     FROM bank_accounts WHERE tenant_id = $1),
			  $11,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			RETURNING *
		)
		SELECT `+bankAccCols+`
		FROM ins ba
		JOIN ledger_accounts a ON a.id = ba.ledger_account_id`,
		in.TenantID, in.LedgerAccountID, in.BankName, in.BranchName,
		in.AccountNumber, in.IBAN, in.CardNumber, cur,
		in.OpeningBalance, in.Notes, name,
	)
	acc, err := scanBankAccount(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			if strings.Contains(err.Error(), "account_number") {
				return nil, apperror.New("DUPLICATE_ACCOUNT_NUMBER",
					"حساب بانکی با این شماره قبلاً ثبت شده است", 409)
			}
			return nil, apperror.New("LEDGER_ACCOUNT_BUSY",
				"این سرفصل قبلاً به حساب بانکی دیگری متصل است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create bank account: %w", err))
	}
	return acc, nil
}

func (r *bankRepo) GetAccount(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankAccount, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+bankAccCols+`
		 FROM bank_accounts ba
		 JOIN ledger_accounts a ON a.id = ba.ledger_account_id
		 WHERE ba.id=$1 AND ba.tenant_id=$2`,
		id, tenantID)
	acc, err := scanBankAccount(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return acc, nil
}

func (r *bankRepo) UpdateAccount(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateBankAccountInput,
) (*domain.BankAccount, error) {
	_, err := r.db.Exec(ctx, `
		UPDATE bank_accounts SET
			bank_name=$1, branch_name=$2, account_number=$3,
			iban=$4, card_number=$5, is_active=$6, notes=$7,
			updated_at=NOW()
		WHERE id=$8 AND tenant_id=$9`,
		in.BankName, in.BranchName, in.AccountNumber,
		in.IBAN, in.CardNumber, in.IsActive, in.Notes,
		id, tenantID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_ACCOUNT_NUMBER",
				"شماره حساب تکراری", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetAccount(ctx, tenantID, id)
}

func (r *bankRepo) DeleteAccount(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک statement ها
	has, err := r.HasStatements(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if has {
		return apperror.New("HAS_STATEMENTS",
			"این حساب دارای صورتحساب است و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM bank_accounts WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
	}
	return nil
}

func (r *bankRepo) ListAccounts(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.BankAccount, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+bankAccCols+`
		 FROM bank_accounts ba
		 JOIN ledger_accounts a ON a.id = ba.ledger_account_id
		 WHERE ba.tenant_id=$1
		 ORDER BY ba.is_active DESC, ba.bank_name, ba.account_number`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankAccount{}
	for rows.Next() {
		acc, err := scanBankAccount(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, acc)
	}
	return result, nil
}

func (r *bankRepo) HasStatements(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM bank_statements WHERE tenant_id=$1 AND bank_account_id=$2 LIMIT 1`,
		tenantID, id).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n > 0, nil
}

// ════════════════════════════════════════════════════════════════
// Statements
// ════════════════════════════════════════════════════════════════

const stmtCols = `
	s.id, s.tenant_id, s.bank_account_id, s.period_start, s.period_end,
	s.opening_balance, s.closing_balance, s.source, COALESCE(s.source_file_name,''),
	s.status, COALESCE(s.notes,''), s.created_at, s.created_by
`

func scanStatement(row pgx.Row) (*domain.BankStatement, error) {
	s := &domain.BankStatement{}
	var src, status string
	err := row.Scan(
		&s.ID, &s.TenantID, &s.BankAccountID, &s.PeriodStart, &s.PeriodEnd,
		&s.OpeningBalance, &s.ClosingBalance, &src, &s.SourceFileName,
		&status, &s.Notes, &s.CreatedAt, &s.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	s.Source = domain.BankStatementSource(src)
	s.Status = domain.BankStatementStatus(status)
	return s, nil
}

func (r *bankRepo) CreateStatement(
	ctx context.Context, in *domain.CreateBankStatementInput,
) (*domain.BankStatement, error) {
	// تراکنش: statement + transactions در یک نوبت
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	src := in.Source
	if src == "" {
		src = domain.BankStatementSourceManual
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO bank_statements
		  (tenant_id, bank_account_id, period_start, period_end,
		   opening_balance, closing_balance, source, source_file_name, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING `+stmtCols,
		in.TenantID, in.BankAccountID, in.PeriodStart, in.PeriodEnd,
		in.OpeningBalance, in.ClosingBalance, string(src), in.SourceFileName,
		in.Notes, in.CreatedBy,
	)
	s, err := scanStatement(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert statement: %w", err))
	}

	// تراکنش‌ها
	for i, txIn := range in.Transactions {
		_, err := tx.Exec(ctx, `
			INSERT INTO bank_transactions
			  (tenant_id, statement_id, bank_account_id, transaction_date, value_date,
			   debit_amount, credit_amount, description, reference_number, counterparty,
			   running_balance)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			in.TenantID, s.ID, in.BankAccountID, txIn.TransactionDate, txIn.ValueDate,
			txIn.DebitAmount, txIn.CreditAmount, txIn.Description,
			txIn.ReferenceNumber, txIn.Counterparty, txIn.RunningBalance,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert tx %d: %w", i, err))
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetStatement(ctx, in.TenantID, s.ID)
}

func (r *bankRepo) GetStatement(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankStatement, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+stmtCols+` FROM bank_statements s WHERE s.id=$1 AND s.tenant_id=$2`,
		id, tenantID)
	s, err := scanStatement(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("STATEMENT_NOT_FOUND", "صورتحساب یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// counts
	_ = r.db.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE match_status IN ('matched','partial')),
			COUNT(*) FILTER (WHERE match_status = 'unmatched')
		FROM bank_transactions WHERE statement_id=$1`,
		id).Scan(&s.TransactionCount, &s.MatchedCount, &s.UnmatchedCount)
	return s, nil
}

func (r *bankRepo) ListStatements(
	ctx context.Context, tenantID, bankAccountID uuid.UUID,
) ([]*domain.BankStatement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+stmtCols+`,
		  (SELECT COUNT(*) FROM bank_transactions WHERE statement_id = s.id),
		  (SELECT COUNT(*) FROM bank_transactions WHERE statement_id = s.id AND match_status IN ('matched','partial')),
		  (SELECT COUNT(*) FROM bank_transactions WHERE statement_id = s.id AND match_status = 'unmatched')
		FROM bank_statements s
		WHERE s.tenant_id=$1 AND s.bank_account_id=$2
		ORDER BY s.period_end DESC`,
		tenantID, bankAccountID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankStatement{}
	for rows.Next() {
		s := &domain.BankStatement{}
		var src, status string
		err := rows.Scan(
			&s.ID, &s.TenantID, &s.BankAccountID, &s.PeriodStart, &s.PeriodEnd,
			&s.OpeningBalance, &s.ClosingBalance, &src, &s.SourceFileName,
			&status, &s.Notes, &s.CreatedAt, &s.CreatedBy,
			&s.TransactionCount, &s.MatchedCount, &s.UnmatchedCount,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		s.Source = domain.BankStatementSource(src)
		s.Status = domain.BankStatementStatus(status)
		result = append(result, s)
	}
	return result, nil
}

func (r *bankRepo) SetStatementStatus(
	ctx context.Context, tenantID, id uuid.UUID, status domain.BankStatementStatus,
) error {
	cmd, err := r.db.Exec(ctx,
		`UPDATE bank_statements SET status=$3 WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, string(status))
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("STATEMENT_NOT_FOUND", "صورتحساب یافت نشد", 404)
	}
	return nil
}

func (r *bankRepo) DeleteStatement(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: نباید reconciled باشد
	var status string
	if err := r.db.QueryRow(ctx,
		`SELECT status FROM bank_statements WHERE id=$1 AND tenant_id=$2`,
		id, tenantID).Scan(&status); err != nil {
		return apperror.New("STATEMENT_NOT_FOUND", "صورتحساب یافت نشد", 404)
	}
	if status == "reconciled" {
		return apperror.New("CANNOT_DELETE_RECONCILED",
			"صورتحساب reconciled شده قابل حذف نیست", 409)
	}
	_, err := r.db.Exec(ctx,
		`DELETE FROM bank_statements WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Transactions
// ════════════════════════════════════════════════════════════════

const txCols = `
	t.id, t.tenant_id, t.statement_id, t.bank_account_id,
	t.transaction_date, t.value_date, t.debit_amount, t.credit_amount,
	COALESCE(t.description,''), COALESCE(t.reference_number,''), COALESCE(t.counterparty,''),
	t.match_status, t.running_balance, COALESCE(t.notes,''), t.created_at
`

func scanTransaction(row pgx.Row) (*domain.BankTransaction, error) {
	t := &domain.BankTransaction{}
	var status string
	err := row.Scan(
		&t.ID, &t.TenantID, &t.StatementID, &t.BankAccountID,
		&t.TransactionDate, &t.ValueDate, &t.DebitAmount, &t.CreditAmount,
		&t.Description, &t.ReferenceNumber, &t.Counterparty,
		&status, &t.RunningBalance, &t.Notes, &t.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	t.MatchStatus = domain.BankMatchStatus(status)
	return t, nil
}

func (r *bankRepo) CreateTransactions(
	ctx context.Context, statementID, tenantID, bankAccountID uuid.UUID,
	txs []domain.CreateBankTransactionInput,
) ([]*domain.BankTransaction, error) {
	if len(txs) == 0 {
		return nil, nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	result := make([]*domain.BankTransaction, 0, len(txs))
	for _, in := range txs {
		row := tx.QueryRow(ctx, `
			INSERT INTO bank_transactions
			  (tenant_id, statement_id, bank_account_id, transaction_date, value_date,
			   debit_amount, credit_amount, description, reference_number, counterparty,
			   running_balance)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			RETURNING `+txCols,
			tenantID, statementID, bankAccountID, in.TransactionDate, in.ValueDate,
			in.DebitAmount, in.CreditAmount, in.Description,
			in.ReferenceNumber, in.Counterparty, in.RunningBalance,
		)
		t, err := scanTransaction(row)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, t)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return result, nil
}

func (r *bankRepo) ListTransactions(
	ctx context.Context, tenantID, statementID uuid.UUID, status *domain.BankMatchStatus,
) ([]*domain.BankTransaction, error) {
	args := []any{tenantID, statementID}
	where := "t.tenant_id=$1 AND t.statement_id=$2"
	if status != nil {
		where += " AND t.match_status=$3"
		args = append(args, string(*status))
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+txCols+` FROM bank_transactions t WHERE `+where+
			` ORDER BY t.transaction_date, t.created_at`,
		args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankTransaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, t)
	}
	return result, nil
}

func (r *bankRepo) GetTransaction(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankTransaction, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+txCols+` FROM bank_transactions t WHERE t.id=$1 AND t.tenant_id=$2`,
		id, tenantID)
	t, err := scanTransaction(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BANK_TX_NOT_FOUND", "تراکنش یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *bankRepo) SetTransactionStatus(
	ctx context.Context, tenantID, id uuid.UUID, status domain.BankMatchStatus,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE bank_transactions SET match_status=$3 WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, string(status))
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *bankRepo) DeleteTransaction(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM bank_transactions WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("BANK_TX_NOT_FOUND", "تراکنش یافت نشد", 404)
	}
	return nil
}

// ── Helper: زمان context (unused warning suppression) ────────────
var _ = time.Now
var _ = decimal.Zero
