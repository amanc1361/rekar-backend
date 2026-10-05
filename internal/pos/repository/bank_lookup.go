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

// BankLookup — حساب بانکی تسویه‌ی POS از حساب‌های نقدی خزانه‌داری (cash_accounts نوع bank)؛ سرفصل = معین تفصیلی حساب.
// (ماژول «صندوق و بانک» قدیمی و تراکنش‌های بانکی آن حذف شد.)
type BankLookup struct{ db *pgxpool.Pool }

func NewBankLookup(db *pgxpool.Pool) *BankLookup { return &BankLookup{db: db} }

func (b *BankLookup) GetBankAccount(ctx context.Context, tenantID, id uuid.UUID) (*domain.BankAccountRef, error) {
	r := &domain.BankAccountRef{}
	err := b.db.QueryRow(ctx, `SELECT COALESCE(c.bank_name, c.title), t.moen_id FROM cash_accounts c
	                          JOIN tafsili_accounts t ON t.id = c.accounting_detail_id
	                         WHERE c.id = $1 AND c.tenant_id = $2 AND c.kind = 'bank'`, id, tenantID).
		Scan(&r.BankName, &r.LedgerAccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}

// GetBankTransaction — تراکنش‌های بانکی سیستم قدیمی «صندوق و بانک» حذف (بایگانی) شده‌اند؛ تطبیق با صورتحساب بانک
// در «خزانه‌داری ← تطبیق بانکی» انجام می‌شود.
func (b *BankLookup) GetBankTransaction(ctx context.Context, tenantID, id uuid.UUID) (*domain.BankTxRef, error) {
	return nil, apperror.New("BANK_TX_UNSUPPORTED", "پیوند تسویه به تراکنش بانکی سیستم قدیمی دیگر پشتیبانی نمی‌شود؛ تطبیق بانکی را در خزانه‌داری انجام دهید", 400)
}
