// Package posting — تولید سند حسابداری از تراکنش‌های خزانه
package posting

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	treasurydomain "github.com/saas-accounting/backend/internal/treasury/domain"
	"github.com/shopspring/decimal"
)

type Engine struct {
	settings     treasurydomain.TreasurySettingsRepository
	cashBoxes    treasurydomain.CashBoxRepository
	bankAccounts treasurydomain.BankAccountRepository
	accounts     accdomain.AccountRepository
	createDraft  *accjournal.CreateDraftUseCase
	promoteTemp  *accjournal.PromoteToTempUseCase
	postFinal    *accjournal.PostFinalUseCase
	reverseEntry *accjournal.ReverseEntryUseCase
}

func NewEngine(
	settings treasurydomain.TreasurySettingsRepository,
	cashBoxes treasurydomain.CashBoxRepository,
	bankAccounts treasurydomain.BankAccountRepository,
	accounts accdomain.AccountRepository,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverseEntry *accjournal.ReverseEntryUseCase,
) *Engine {
	return &Engine{
		settings: settings, cashBoxes: cashBoxes, bankAccounts: bankAccounts,
		accounts: accounts, createDraft: createDraft, promoteTemp: promoteTemp,
		postFinal: postFinal, reverseEntry: reverseEntry,
	}
}

// PostTransaction — ثبت سند برای تراکنش خزانه
func (e *Engine) PostTransaction(
	ctx context.Context,
	tx *treasurydomain.TreasuryTransaction,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	var treasuryAccID *uuid.UUID
	if tx.AccountType == treasurydomain.AccountCashBox && tx.CashBoxID != nil {
		cb, err := e.cashBoxes.GetByID(ctx, *tx.CashBoxID, tx.TenantID)
		if err != nil {
			return nil, err
		}
		treasuryAccID = cb.LedgerAccountID
	} else if tx.AccountType == treasurydomain.AccountBank && tx.BankAccountID != nil {
		ba, err := e.bankAccounts.GetByID(ctx, *tx.BankAccountID, tx.TenantID)
		if err != nil {
			return nil, err
		}
		treasuryAccID = ba.LedgerAccountID
	}

	if treasuryAccID == nil {
		return nil, apperror.New("MISSING_LEDGER_ACCOUNT",
			"حساب دفترکل برای صندوق/بانک تنظیم نشده است", 400)
	}
	if tx.CounterpartyAccountID == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY", "حساب طرف مقابل الزامی است", 400)
	}

	desc := buildDescription(tx)
	ref := tx.Reference
	if ref == "" {
		ref = "TREASURY-" + strconv.Itoa(tx.TransactionNumber)
	}

	var lines []accdomain.CreateLineInput
	if tx.Direction == treasurydomain.TreasuryIn {
		lines = []accdomain.CreateLineInput{
			{AccountID: *treasuryAccID, Description: desc + " — ورود وجه",
				Debit: tx.Amount, Credit: decimal.Zero,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
			{AccountID: *tx.CounterpartyAccountID, Description: desc + " — منشأ",
				Debit: decimal.Zero, Credit: tx.Amount,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
		}
	} else {
		lines = []accdomain.CreateLineInput{
			{AccountID: *tx.CounterpartyAccountID, Description: desc + " — مصرف",
				Debit: tx.Amount, Credit: decimal.Zero,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
			{AccountID: *treasuryAccID, Description: desc + " — خروج وجه",
				Debit: decimal.Zero, Credit: tx.Amount,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
		}
	}

	return e.postEntry(ctx, tx.TenantID, tx.FiscalYearID, tx.TransactionDate, userID, lines, desc, ref, &tx.ID)
}

// PostTransfer
func (e *Engine) PostTransfer(
	ctx context.Context,
	t *treasurydomain.InternalTransfer,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	fromAccID, err := e.resolveAccountForType(ctx, t.TenantID, t.FromType, t.FromCashBoxID, t.FromBankID)
	if err != nil {
		return nil, err
	}
	toAccID, err := e.resolveAccountForType(ctx, t.TenantID, t.ToType, t.ToCashBoxID, t.ToBankID)
	if err != nil {
		return nil, err
	}

	settings, _ := e.settings.Get(ctx, t.TenantID)
	feeAccID := t.FeeAccountID
	if feeAccID == nil && settings != nil {
		feeAccID = settings.DefaultBankFeeAccountID
	}
	if t.Fee.IsPositive() && feeAccID == nil {
		return nil, apperror.New("MISSING_FEE_ACCOUNT",
			"کارمزد بانکی نیاز به حساب هزینه دارد", 400)
	}

	desc := "انتقال داخلی #" + strconv.Itoa(t.TransferNumber)
	if t.Description != "" {
		desc += " — " + t.Description
	}
	ref := t.Reference
	if ref == "" {
		ref = "TRANSFER-" + strconv.Itoa(t.TransferNumber)
	}

	lines := []accdomain.CreateLineInput{
		{AccountID: *toAccID, Description: desc + " — ورود وجه",
			Debit: t.Amount, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
	}
	if t.Fee.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: *feeAccID, Description: desc + " — کارمزد بانکی",
			Debit: t.Fee, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}
	lines = append(lines, accdomain.CreateLineInput{
		AccountID: *fromAccID, Description: desc + " — خروج وجه",
		Debit: decimal.Zero, Credit: t.Amount.Add(t.Fee),
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})

	return e.postEntry(ctx, t.TenantID, t.FiscalYearID, t.TransferDate, userID, lines, desc, ref, &t.ID)
}

// Reverse
func (e *Engine) Reverse(
	ctx context.Context,
	tenantID, journalID, userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	reversal, err := e.reverseEntry.Execute(ctx, tenantID,
		&accjournal.ReverseEntryInput{
			SourceEntryID: journalID,
			ReversalDate:  time.Now(),
			Reason:        reason,
		}, userID)
	if err != nil {
		return nil, apperror.New("REVERSE_FAILED", "خطا در ابطال: "+err.Error(), 500)
	}
	return &reversal.ID, nil
}

// PostChequeDeposit — چک دریافتی به بانک
func (e *Engine) PostChequeDeposit(
	ctx context.Context,
	c *treasurydomain.Cheque,
	bankAccountID uuid.UUID,
	fyID uuid.UUID,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	bankAcc, err := e.bankAccounts.GetByID(ctx, bankAccountID, c.TenantID)
	if err != nil {
		return nil, err
	}
	if bankAcc.LedgerAccountID == nil {
		return nil, apperror.New("MISSING_LEDGER", "حساب دفترکل بانک تنظیم نشده", 400)
	}
	settings, _ := e.settings.Get(ctx, c.TenantID)
	if settings == nil || settings.DefaultChequeReceivableAccountID == nil {
		return nil, apperror.New("MISSING_CHEQUE_ACC",
			"حساب اسناد دریافتنی پیش‌فرض را تنظیم کنید", 400)
	}

	desc := "سپرده‌گذاری چک #" + c.ChequeNumber

	lines := []accdomain.CreateLineInput{
		{AccountID: *bankAcc.LedgerAccountID, Description: desc,
			Debit: c.Amount, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
		{AccountID: *settings.DefaultChequeReceivableAccountID, Description: desc,
			Debit: decimal.Zero, Credit: c.Amount,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
	}
	return e.postEntry(ctx, c.TenantID, fyID, c.IssueDate, userID, lines, desc, "CHQ-DEP-"+c.ChequeNumber, &c.ID)
}

// PostChequeBounce
func (e *Engine) PostChequeBounce(
	ctx context.Context,
	c *treasurydomain.Cheque,
	customerAccountID uuid.UUID,
	fyID uuid.UUID,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	settings, _ := e.settings.Get(ctx, c.TenantID)
	if settings == nil {
		return nil, apperror.New("NO_SETTINGS", "تنظیمات خزانه موجود نیست", 400)
	}

	var sourceAccID *uuid.UUID
	if c.Status == treasurydomain.ChequeDeposited && c.DepositedToAccountID != nil {
		ba, _ := e.bankAccounts.GetByID(ctx, *c.DepositedToAccountID, c.TenantID)
		if ba != nil {
			sourceAccID = ba.LedgerAccountID
		}
	}
	if sourceAccID == nil {
		sourceAccID = settings.DefaultChequeReceivableAccountID
	}
	if sourceAccID == nil {
		return nil, apperror.New("MISSING_ACC", "حساب منشأ چک یافت نشد", 400)
	}

	desc := "برگشت چک #" + c.ChequeNumber + " از " + c.PayerName

	lines := []accdomain.CreateLineInput{
		{AccountID: customerAccountID, Description: desc,
			Debit: c.Amount, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
		{AccountID: *sourceAccID, Description: desc,
			Debit: decimal.Zero, Credit: c.Amount,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1)},
	}
	return e.postEntry(ctx, c.TenantID, fyID, c.IssueDate, userID, lines, desc, "CHQ-BOUNCE-"+c.ChequeNumber, &c.ID)
}

// Helpers

func (e *Engine) resolveAccountForType(
	ctx context.Context,
	tenantID uuid.UUID,
	at treasurydomain.TreasuryAccountType,
	cashBoxID, bankID *uuid.UUID,
) (*uuid.UUID, error) {
	if at == treasurydomain.AccountCashBox && cashBoxID != nil {
		cb, err := e.cashBoxes.GetByID(ctx, *cashBoxID, tenantID)
		if err != nil {
			return nil, err
		}
		if cb.LedgerAccountID == nil {
			return nil, apperror.New("NO_LEDGER", "حساب دفترکل صندوق تنظیم نشده", 400)
		}
		return cb.LedgerAccountID, nil
	}
	if at == treasurydomain.AccountBank && bankID != nil {
		ba, err := e.bankAccounts.GetByID(ctx, *bankID, tenantID)
		if err != nil {
			return nil, err
		}
		if ba.LedgerAccountID == nil {
			return nil, apperror.New("NO_LEDGER", "حساب دفترکل بانک تنظیم نشده", 400)
		}
		return ba.LedgerAccountID, nil
	}
	return nil, apperror.New("INVALID_ACCOUNT", "حساب نامعتبر", 400)
}

func (e *Engine) postEntry(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
	entryDate time.Time,
	userID uuid.UUID,
	lines []accdomain.CreateLineInput,
	description, reference string,
	sourceRef *uuid.UUID,
) (*uuid.UUID, error) {
	input := &accdomain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		EntryDate:       entryDate,
		Description:     description,
		ReferenceNumber: reference,
		Source:          accdomain.SourceEvent,
		SourceRef:       sourceRef,
		Lines:           lines,
	}
	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED", "خطا در ایجاد سند مالی: "+err.Error(), 500)
	}
	return &entry.ID, nil
}

func buildDescription(tx *treasurydomain.TreasuryTransaction) string {
	dirText := "ورود"
	if tx.Direction == treasurydomain.TreasuryOut {
		dirText = "خروج"
	}
	accText := "صندوق"
	if tx.AccountType == treasurydomain.AccountBank {
		accText = "بانک"
	}
	return fmt.Sprintf("تراکنش %s %s #%d", dirText, accText, tx.TransactionNumber)
}
