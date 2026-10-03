package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

type statementRepo struct{ db *pgxpool.Pool }

func NewBankStatementRepo(db *pgxpool.Pool) domain.BankStatementRepository {
	return &statementRepo{db: db}
}

func (r *statementRepo) Create(ctx context.Context, s *domain.BankStatement) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var statementID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO bank_statements
		  (tenant_id, bank_account_id, statement_date, period_start, period_end,
		   opening_balance, closing_balance, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id`,
		s.TenantID, s.BankAccountID, s.StatementDate, s.PeriodStart, s.PeriodEnd,
		s.OpeningBalance, s.ClosingBalance,
		func() interface{} {
			if s.Notes == "" {
				return nil
			}
			return s.Notes
		}(),
		s.CreatedBy,
	).Scan(&statementID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	s.ID = statementID

	for _, line := range s.Lines {
		var lid uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO bank_statement_lines (statement_id, line_date, description, reference, debit, credit)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			statementID, line.LineDate, line.Description,
			func() interface{} {
				if line.Reference == "" {
					return nil
				}
				return line.Reference
			}(),
			line.Debit, line.Credit,
		).Scan(&lid)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		line.ID = lid
		line.StatementID = statementID
	}
	return tx.Commit(ctx)
}

func (r *statementRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.BankStatement, error) {
	s := &domain.BankStatement{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, bank_account_id, statement_date, period_start, period_end,
		       opening_balance, closing_balance, COALESCE(notes, ''), created_at, created_by
		FROM bank_statements WHERE id=$1 AND tenant_id=$2`,
		id, tenantID,
	).Scan(&s.ID, &s.TenantID, &s.BankAccountID, &s.StatementDate, &s.PeriodStart, &s.PeriodEnd,
		&s.OpeningBalance, &s.ClosingBalance, &s.Notes, &s.CreatedAt, &s.CreatedBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("STATEMENT_NOT_FOUND", "صورت‌حساب یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, statement_id, line_date, description, COALESCE(reference, ''),
		       debit, credit, matched_transaction_id, is_matched
		FROM bank_statement_lines WHERE statement_id=$1 ORDER BY line_date`,
		s.ID)
	if err != nil {
		return s, nil
	}
	defer rows.Close()
	for rows.Next() {
		l := &domain.BankStatementLine{}
		if err := rows.Scan(&l.ID, &l.StatementID, &l.LineDate, &l.Description, &l.Reference,
			&l.Debit, &l.Credit, &l.MatchedTransactionID, &l.IsMatched); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		s.Lines = append(s.Lines, l)
	}
	return s, nil
}

func (r *statementRepo) List(ctx context.Context, tenantID, bankID uuid.UUID) ([]*domain.BankStatement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, bank_account_id, statement_date, period_start, period_end,
		       opening_balance, closing_balance, COALESCE(notes, ''), created_at, created_by
		FROM bank_statements WHERE tenant_id=$1 AND bank_account_id=$2 ORDER BY statement_date DESC`,
		tenantID, bankID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.BankStatement
	for rows.Next() {
		s := &domain.BankStatement{}
		if err := rows.Scan(&s.ID, &s.TenantID, &s.BankAccountID, &s.StatementDate, &s.PeriodStart, &s.PeriodEnd,
			&s.OpeningBalance, &s.ClosingBalance, &s.Notes, &s.CreatedAt, &s.CreatedBy); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *statementRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	res, err := r.db.Exec(ctx, `DELETE FROM bank_statements WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("STATEMENT_NOT_FOUND", "صورت‌حساب یافت نشد", 404)
	}
	return nil
}

func (r *statementRepo) MatchLine(ctx context.Context, lineID, txID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE bank_statement_lines SET matched_transaction_id=$1, is_matched=TRUE WHERE id=$2`,
		txID, lineID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE treasury_transactions SET is_reconciled=TRUE, reconciled_at=NOW() WHERE id=$1`,
		txID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return tx.Commit(ctx)
}

func (r *statementRepo) UnmatchLine(ctx context.Context, lineID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var txID *uuid.UUID
	_ = tx.QueryRow(ctx, `SELECT matched_transaction_id FROM bank_statement_lines WHERE id=$1`, lineID).Scan(&txID)

	if _, err := tx.Exec(ctx, `
		UPDATE bank_statement_lines SET matched_transaction_id=NULL, is_matched=FALSE WHERE id=$1`, lineID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if txID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE treasury_transactions SET is_reconciled=FALSE, reconciled_at=NULL WHERE id=$1`, *txID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

// ── Settings ────────────────────────────────────────────────────

type settingsRepo struct{ db *pgxpool.Pool }

func NewTreasurySettingsRepo(db *pgxpool.Pool) domain.TreasurySettingsRepository {
	return &settingsRepo{db: db}
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.TreasurySettings, error) {
	s := &domain.TreasurySettings{TenantID: tenantID}
	err := r.db.QueryRow(ctx, `
		SELECT default_cash_box_id, default_bank_account_id,
		       default_cheque_receivable_account_id, default_cheque_payable_account_id,
		       default_bank_fee_account_id, updated_at
		FROM treasury_settings WHERE tenant_id=$1`,
		tenantID,
	).Scan(
		&s.DefaultCashBoxID, &s.DefaultBankAccountID,
		&s.DefaultChequeReceivableAccountID, &s.DefaultChequePayableAccountID,
		&s.DefaultBankFeeAccountID, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, s *domain.TreasurySettings) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO treasury_settings
		  (tenant_id, default_cash_box_id, default_bank_account_id,
		   default_cheque_receivable_account_id, default_cheque_payable_account_id,
		   default_bank_fee_account_id, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
		  default_cash_box_id = EXCLUDED.default_cash_box_id,
		  default_bank_account_id = EXCLUDED.default_bank_account_id,
		  default_cheque_receivable_account_id = EXCLUDED.default_cheque_receivable_account_id,
		  default_cheque_payable_account_id = EXCLUDED.default_cheque_payable_account_id,
		  default_bank_fee_account_id = EXCLUDED.default_bank_fee_account_id,
		  updated_at = NOW()`,
		s.TenantID, s.DefaultCashBoxID, s.DefaultBankAccountID,
		s.DefaultChequeReceivableAccountID, s.DefaultChequePayableAccountID,
		s.DefaultBankFeeAccountID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
