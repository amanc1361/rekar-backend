package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/shopspring/decimal"
)

type bankAccountRepo struct{ db *pgxpool.Pool }

func NewBankAccountRepo(db *pgxpool.Pool) domain.BankAccountRepository {
	return &bankAccountRepo{db: db}
}

const bankCols = `id, tenant_id, code, name, COALESCE(description, ''),
	bank_name, COALESCE(branch_name, ''), COALESCE(branch_code, ''),
	account_number, COALESCE(iban, ''), COALESCE(card_number, ''),
	COALESCE(swift_code, ''), account_type, currency_code,
	ledger_account_id, COALESCE(holder_name, ''), opening_balance,
	is_active, is_default, COALESCE(notes, ''), created_at, updated_at`

func (r *bankAccountRepo) scan(row pgx.Row) (*domain.BankAccount, error) {
	b := &domain.BankAccount{}
	err := row.Scan(
		&b.ID, &b.TenantID, &b.Code, &b.Name, &b.Description,
		&b.BankName, &b.BranchName, &b.BranchCode,
		&b.AccountNumber, &b.IBAN, &b.CardNumber, &b.SwiftCode,
		&b.AccountType, &b.CurrencyCode,
		&b.LedgerAccountID, &b.HolderName, &b.OpeningBalance,
		&b.IsActive, &b.IsDefault, &b.Notes,
		&b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func nullableB(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *bankAccountRepo) Create(ctx context.Context, in *domain.CreateBankAccountInput) (*domain.BankAccount, error) {
	if in.IsDefault {
		_ = r.UnsetDefault(ctx, in.TenantID)
	}
	if in.AccountType == "" {
		in.AccountType = domain.BankAccountCurrent
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO bank_accounts
		  (tenant_id, code, name, description, bank_name, branch_name, branch_code,
		   account_number, iban, card_number, swift_code, account_type, currency_code,
		   ledger_account_id, holder_name, opening_balance, is_default, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		RETURNING `+bankCols,
		in.TenantID, in.Code, in.Name, nullableB(in.Description),
		in.BankName, nullableB(in.BranchName), nullableB(in.BranchCode),
		in.AccountNumber, nullableB(in.IBAN), nullableB(in.CardNumber), nullableB(in.SwiftCode),
		in.AccountType, in.CurrencyCode,
		in.LedgerAccountID, nullableB(in.HolderName), in.OpeningBalance,
		in.IsDefault, nullableB(in.Notes),
	)
	b, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *bankAccountRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.BankAccount, error) {
	row := r.db.QueryRow(ctx, `SELECT `+bankCols+` FROM bank_accounts WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	b, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *bankAccountRepo) List(ctx context.Context, f *domain.ListBankAccountsFilter) ([]*domain.BankAccount, error) {
	args := []any{f.TenantID}
	q := `SELECT ` + bankCols + ` FROM bank_accounts WHERE tenant_id = $1`
	if f.IsActive != nil {
		args = append(args, *f.IsActive)
		q += fmt.Sprintf(" AND is_active = $%d", len(args))
	}
	q += " ORDER BY is_default DESC, name ASC"
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.BankAccount
	for rows.Next() {
		b, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *bankAccountRepo) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateBankAccountInput) (*domain.BankAccount, error) {
	if in.IsDefault {
		_ = r.UnsetDefault(ctx, tenantID)
	}
	row := r.db.QueryRow(ctx, `
		UPDATE bank_accounts
		SET name=$1, description=$2, branch_name=$3, branch_code=$4,
		    iban=$5, card_number=$6, swift_code=$7, account_type=$8,
		    ledger_account_id=$9, holder_name=$10, is_active=$11, is_default=$12, notes=$13,
		    updated_at=NOW()
		WHERE id=$14 AND tenant_id=$15
		RETURNING `+bankCols,
		in.Name, nullableB(in.Description), nullableB(in.BranchName), nullableB(in.BranchCode),
		nullableB(in.IBAN), nullableB(in.CardNumber), nullableB(in.SwiftCode), in.AccountType,
		in.LedgerAccountID, nullableB(in.HolderName), in.IsActive, in.IsDefault, nullableB(in.Notes),
		id, tenantID,
	)
	b, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *bankAccountRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	var txCount int
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM treasury_transactions WHERE bank_account_id=$1`, id).Scan(&txCount)
	if txCount > 0 {
		return apperror.New("BANK_HAS_TX", "حساب بانکی دارای تراکنش است و حذف نمی‌شود", 409)
	}
	res, err := r.db.Exec(ctx, `DELETE FROM bank_accounts WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
	}
	return nil
}

// GetBalance — opening_balance + جمع تراکنش‌های غیرابطالی
func (r *bankAccountRepo) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	var opening decimal.Decimal
	_ = r.db.QueryRow(ctx, `SELECT opening_balance FROM bank_accounts WHERE id=$1`, id).Scan(&opening)

	var net decimal.Decimal
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'in' THEN amount ELSE -amount END), 0)
		FROM treasury_transactions
		WHERE bank_account_id = $1 AND tenant_id = $2 AND is_voided = FALSE`,
		id, tenantID,
	).Scan(&net)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return opening.Add(net), nil
}

func (r *bankAccountRepo) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var max int
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(CAST(NULLIF(REGEXP_REPLACE(code, '\D', '', 'g'), '') AS INT)), 0)
		FROM bank_accounts WHERE tenant_id = $1`, tenantID).Scan(&max)
	return fmt.Sprintf("BA%03d", max+1), nil
}

func (r *bankAccountRepo) UnsetDefault(ctx context.Context, tenantID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE bank_accounts SET is_default = FALSE WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
