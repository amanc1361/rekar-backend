package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/saas-accounting/backend/internal/treasurylegacy/posting"
)

// ── Treasury Transaction Use Case ────────────────────────────

type TransactionUseCase struct {
	repo    domain.TreasuryTransactionRepository
	posting *posting.Engine
}

func NewTransactionUseCase(r domain.TreasuryTransactionRepository, p *posting.Engine) *TransactionUseCase {
	return &TransactionUseCase{repo: r, posting: p}
}

func (uc *TransactionUseCase) Create(ctx context.Context, in *domain.CreateTreasuryTxInput) (*domain.TreasuryTransaction, error) {
	// Validation
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ تراکنش باید مثبت باشد", 400)
	}
	if in.AccountType == domain.AccountCashBox && in.CashBoxID == nil {
		return nil, apperror.New("MISSING_ACCOUNT", "صندوق انتخاب نشده", 400)
	}
	if in.AccountType == domain.AccountBank && in.BankAccountID == nil {
		return nil, apperror.New("MISSING_ACCOUNT", "حساب بانکی انتخاب نشده", 400)
	}
	if in.CounterpartyAccountID == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY", "حساب طرف مقابل الزامی است", 400)
	}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}

	// Next number
	num, err := uc.repo.NextNumber(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}

	tx := &domain.TreasuryTransaction{
		TenantID:               in.TenantID,
		FiscalYearID:           in.FiscalYearID,
		TransactionNumber:      num,
		TransactionDate:        in.TransactionDate,
		Direction:              in.Direction,
		Method:                 in.Method,
		AccountType:            in.AccountType,
		CashBoxID:              in.CashBoxID,
		BankAccountID:          in.BankAccountID,
		Amount:                 in.Amount,
		CurrencyCode:           in.CurrencyCode,
		CounterpartyAccountID:  in.CounterpartyAccountID,
		CounterpartyDimensions: in.CounterpartyDimensions,
		TreasuryLineDimensions: in.TreasuryLineDimensions,
		Reference:              in.Reference,
		Description:            in.Description,
		ChequeID:               in.ChequeID,
		CreatedBy:              in.CreatedBy,
	}

	if err := uc.repo.Create(ctx, tx); err != nil {
		return nil, err
	}

	// repo.Create با اسکن مجدد، فیلدهای فقط-حافظه‌ای (مثل ابعاد) را پاک می‌کند؛
	// آن‌ها را برای posting بازمی‌گردانیم.
	tx.CounterpartyDimensions = in.CounterpartyDimensions
	tx.TreasuryLineDimensions = in.TreasuryLineDimensions

	// Post journal entry
	journalID, err := uc.posting.PostTransaction(ctx, tx, in.CreatedBy)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"تراکنش ایجاد شد اما خطا در سند مالی: "+err.Error(), 500)
	}
	tx.JournalEntryID = journalID
	_ = uc.repo.SetJournalEntry(ctx, tx.ID, *journalID)

	return tx, nil
}

func (uc *TransactionUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.TreasuryTransaction, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *TransactionUseCase) List(ctx context.Context, f *domain.ListTreasuryTxFilter) ([]*domain.TreasuryTransaction, int64, error) {
	return uc.repo.List(ctx, f)
}

func (uc *TransactionUseCase) Void(ctx context.Context, id, tenantID, userID uuid.UUID, reason string) error {
	tx, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if tx.IsVoided {
		return apperror.New("ALREADY_VOIDED", "تراکنش قبلاً ابطال شده", 409)
	}

	// Reverse journal entry
	var reversalID *uuid.UUID
	if tx.JournalEntryID != nil {
		reversalID, err = uc.posting.Reverse(ctx, tenantID, *tx.JournalEntryID, userID, "ابطال تراکنش: "+reason)
		if err != nil {
			return err
		}
	}

	return uc.repo.MarkVoided(ctx, id, userID, reason, reversalID)
}

// ── Internal Transfer Use Case ───────────────────────────────

// ── Bank Statement Use Case ──────────────────────────────────

// helper
func intToStr(i int) string {
	s := ""
	if i < 0 {
		s = "-"
		i = -i
	}
	if i == 0 {
		return s + "0"
	}
	digits := ""
	for i > 0 {
		digits = string(rune('0'+i%10)) + digits
		i /= 10
	}
	return s + digits
}
