package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// BankLookup — خواندن حساب و تراکنش بانکی برای تسویه‌ی POS (سیستم قدیمی POS تا بازطراحی؛ جایگزین بخش
// استفاده‌شده‌ی مخزن بانک قدیمی حسابداری که با حذف تطبیق بانکی قدیمی برداشته شد)
type BankLookup struct{ db *pgxpool.Pool }

func NewBankLookup(db *pgxpool.Pool) *BankLookup { return &BankLookup{db: db} }

func (b *BankLookup) GetBankAccount(ctx context.Context, tenantID, id uuid.UUID) (*domain.BankAccountRef, error) {
	r := &domain.BankAccountRef{}
	err := b.db.QueryRow(ctx, `SELECT ba.bank_name, ba.ledger_account_id FROM bank_accounts ba
	                          JOIN ledger_accounts a ON a.id = ba.ledger_account_id WHERE ba.id = $1 AND ba.tenant_id = $2`, id, tenantID).
		Scan(&r.BankName, &r.LedgerAccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}

func (b *BankLookup) GetBankTransaction(ctx context.Context, tenantID, id uuid.UUID) (*domain.BankTxRef, error) {
	r := &domain.BankTxRef{}
	err := b.db.QueryRow(ctx, `SELECT bank_account_id, credit_amount FROM bank_transactions WHERE id = $1 AND tenant_id = $2`, id, tenantID).
		Scan(&r.BankAccountID, &r.CreditAmount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("BANK_TX_NOT_FOUND", "تراکنش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}
