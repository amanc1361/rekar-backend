// Package bank — مدیریت بانکی + مغایرت‌گیری
//
// Workflow:
//   1. حساب بانکی تعریف می‌شود (با اتصال به یک ledger_account)
//   2. صورتحساب آپلود یا دستی وارد می‌شود (شامل تراکنش‌ها)
//   3. سیستم برای هر unmatched tx پیشنهاد تطبیق ارائه می‌دهد
//   4. کاربر تطبیق‌ها را تایید یا دستی انجام می‌دهد
//   5. وقتی همه تراکنش‌ها تطبیق داده شدند یا کاربر آماده است،
//      Reconciliation نهایی می‌شود (statement status → reconciled)

package bank

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CRUDUseCase struct {
	bankRepo domain.BankRepository
	accounts domain.AccountRepository
}

func NewCRUDUseCase(b domain.BankRepository, a domain.AccountRepository) *CRUDUseCase {
	return &CRUDUseCase{bankRepo: b, accounts: a}
}

// ── Bank Accounts ────────────────────────────────────────────────

func (uc *CRUDUseCase) CreateAccount(
	ctx context.Context, in *domain.CreateBankAccountInput,
) (*domain.BankAccount, error) {
	if strings.TrimSpace(in.BankName) == "" {
		return nil, apperror.New("BANK_NAME_REQUIRED", "نام بانک الزامی است", 400)
	}
	if strings.TrimSpace(in.AccountNumber) == "" {
		return nil, apperror.New("ACCOUNT_NUMBER_REQUIRED", "شماره حساب الزامی است", 400)
	}
	// چک ledger account
	acc, err := uc.accounts.GetByID(ctx, in.TenantID, in.LedgerAccountID)
	if err != nil {
		return nil, apperror.New("LEDGER_ACCOUNT_NOT_FOUND", "حساب در سرفصل یافت نشد", 400)
	}
	if !acc.IsPostable {
		return nil, apperror.New("ACC_NOT_POSTABLE",
			"حساب باید قابل ثبت باشد", 400)
	}
	if acc.AccountType != domain.AccountTypeAsset {
		return nil, apperror.New("ACC_NOT_ASSET",
			"حساب بانک باید از نوع دارایی باشد", 400)
	}

	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	if in.OpeningDate.IsZero() {
		in.OpeningDate = time.Now()
	}

	return uc.bankRepo.CreateAccount(ctx, in)
}

func (uc *CRUDUseCase) GetAccount(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankAccount, error) {
	acc, err := uc.bankRepo.GetAccount(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	// مانده فعلی
	bal, err := uc.bankRepo.GetLedgerBalance(ctx, tenantID, id, time.Now())
	if err == nil {
		acc.CurrentBalance = bal
	}
	return acc, nil
}

func (uc *CRUDUseCase) UpdateAccount(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateBankAccountInput,
) (*domain.BankAccount, error) {
	if strings.TrimSpace(in.BankName) == "" {
		return nil, apperror.New("BANK_NAME_REQUIRED", "نام بانک الزامی است", 400)
	}
	if strings.TrimSpace(in.AccountNumber) == "" {
		return nil, apperror.New("ACCOUNT_NUMBER_REQUIRED", "شماره حساب الزامی است", 400)
	}
	return uc.bankRepo.UpdateAccount(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) DeleteAccount(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.bankRepo.DeleteAccount(ctx, tenantID, id)
}

func (uc *CRUDUseCase) ListAccounts(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.BankAccount, error) {
	accs, err := uc.bankRepo.ListAccounts(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	// محاسبه مانده فعلی هر حساب
	now := time.Now()
	for _, a := range accs {
		bal, err := uc.bankRepo.GetLedgerBalance(ctx, tenantID, a.ID, now)
		if err == nil {
			a.CurrentBalance = bal
		}
	}
	return accs, nil
}

// ── Statements ───────────────────────────────────────────────────

func (uc *CRUDUseCase) CreateStatement(
	ctx context.Context, in *domain.CreateBankStatementInput,
) (*domain.BankStatement, error) {
	// validation
	if in.PeriodEnd.Before(in.PeriodStart) {
		return nil, apperror.New("INVALID_PERIOD", "تاریخ پایان باید بعد از تاریخ شروع باشد", 400)
	}
	if _, err := uc.bankRepo.GetAccount(ctx, in.TenantID, in.BankAccountID); err != nil {
		return nil, err
	}
	// چک تراکنش‌ها
	for i, tx := range in.Transactions {
		if tx.DebitAmount.IsNegative() || tx.CreditAmount.IsNegative() {
			return nil, apperror.New("INVALID_TX_AMOUNT",
				"مبالغ تراکنش نمی‌توانند منفی باشند (ردیف "+itoa(i+1)+")", 400)
		}
		if tx.DebitAmount.IsZero() && tx.CreditAmount.IsZero() {
			return nil, apperror.New("EMPTY_TX",
				"هر تراکنش باید debit یا credit داشته باشد (ردیف "+itoa(i+1)+")", 400)
		}
		if tx.DebitAmount.IsPositive() && tx.CreditAmount.IsPositive() {
			return nil, apperror.New("BOTH_DEBIT_CREDIT",
				"تراکنش نمی‌تواند همزمان debit و credit داشته باشد (ردیف "+itoa(i+1)+")", 400)
		}
		if tx.TransactionDate.Before(in.PeriodStart) || tx.TransactionDate.After(in.PeriodEnd) {
			return nil, apperror.New("TX_DATE_OUT_OF_PERIOD",
				"تاریخ تراکنش باید در بازه صورتحساب باشد (ردیف "+itoa(i+1)+")", 400)
		}
	}
	return uc.bankRepo.CreateStatement(ctx, in)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func (uc *CRUDUseCase) GetStatement(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankStatement, error) {
	return uc.bankRepo.GetStatement(ctx, tenantID, id)
}

func (uc *CRUDUseCase) ListStatements(
	ctx context.Context, tenantID, bankAccountID uuid.UUID,
) ([]*domain.BankStatement, error) {
	return uc.bankRepo.ListStatements(ctx, tenantID, bankAccountID)
}

func (uc *CRUDUseCase) DeleteStatement(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.bankRepo.DeleteStatement(ctx, tenantID, id)
}

// ── Transactions ─────────────────────────────────────────────────

func (uc *CRUDUseCase) ListTransactions(
	ctx context.Context, tenantID, statementID uuid.UUID, status *domain.BankMatchStatus,
) ([]*domain.BankTransaction, error) {
	return uc.bankRepo.ListTransactions(ctx, tenantID, statementID, status)
}

func (uc *CRUDUseCase) GetTransaction(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankTransaction, error) {
	return uc.bankRepo.GetTransaction(ctx, tenantID, id)
}

func (uc *CRUDUseCase) IgnoreTransaction(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.bankRepo.SetTransactionStatus(ctx, tenantID, id, domain.BankMatchIgnored)
}

func (uc *CRUDUseCase) ResetTransactionStatus(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.bankRepo.SetTransactionStatus(ctx, tenantID, id, domain.BankMatchUnmatched)
}

// ── Matching ─────────────────────────────────────────────────────

type CreateMatchInput struct {
	TenantID          uuid.UUID
	BankTransactionID uuid.UUID
	JournalLineID     uuid.UUID
	MatchedAmount     decimal.Decimal
	MatchType         domain.BankMatchType
	UserID            uuid.UUID
}

func (uc *CRUDUseCase) CreateMatch(
	ctx context.Context, in CreateMatchInput,
) (*domain.BankMatchLink, error) {
	// validation
	if !in.MatchedAmount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ تطبیق باید مثبت باشد", 400)
	}
	// چک: مبلغ نباید از مبلغ tx بیشتر باشد
	tx, err := uc.bankRepo.GetTransaction(ctx, in.TenantID, in.BankTransactionID)
	if err != nil {
		return nil, err
	}
	totalAmount := tx.DebitAmount.Add(tx.CreditAmount)
	if in.MatchedAmount.GreaterThan(totalAmount) {
		return nil, apperror.New("AMOUNT_TOO_LARGE",
			"مبلغ تطبیق بیشتر از مبلغ تراکنش است", 400)
	}

	matchedBy := in.UserID
	return uc.bankRepo.CreateMatch(ctx, &domain.BankMatchLink{
		TenantID:          in.TenantID,
		BankTransactionID: in.BankTransactionID,
		JournalLineID:     in.JournalLineID,
		MatchedAmount:     in.MatchedAmount,
		MatchType:         in.MatchType,
		MatchedBy:         &matchedBy,
	})
}

func (uc *CRUDUseCase) DeleteMatch(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.bankRepo.DeleteMatch(ctx, tenantID, id)
}

func (uc *CRUDUseCase) ListMatches(
	ctx context.Context, tenantID, txID uuid.UUID,
) ([]*domain.BankMatchLink, error) {
	return uc.bankRepo.ListMatchesForTransaction(ctx, tenantID, txID)
}

// ── Suggestions ─────────────────────────────────────────────

func (uc *CRUDUseCase) SuggestMatches(
	ctx context.Context, tenantID, txID uuid.UUID,
) ([]*domain.MatchSuggestion, error) {
	return uc.bankRepo.SuggestMatches(ctx, tenantID, txID, 7)
}

func (uc *CRUDUseCase) ListUnmatchedLedgerLines(
	ctx context.Context, tenantID, bankAccountID uuid.UUID, fromDate, toDate time.Time,
) ([]*domain.UnmatchedJournalLine, error) {
	return uc.bankRepo.ListUnmatchedJournalLines(ctx, tenantID, bankAccountID, fromDate, toDate)
}

// ── Reconciliation ──────────────────────────────────────────

type ReconcileInput struct {
	TenantID    uuid.UUID
	StatementID uuid.UUID
	Notes       string
	UserID      uuid.UUID
}

func (uc *CRUDUseCase) Reconcile(
	ctx context.Context, in ReconcileInput,
) (*domain.BankReconciliation, error) {
	// 1) دریافت statement
	stmt, err := uc.bankRepo.GetStatement(ctx, in.TenantID, in.StatementID)
	if err != nil {
		return nil, err
	}
	if stmt.Status != domain.BankStatementOpen {
		return nil, apperror.New("STATEMENT_NOT_OPEN",
			"فقط صورتحساب در وضعیت open قابل reconcile است", 409)
	}

	// 2) مانده دفتر در تاریخ پایان دوره
	ledgerBalance, err := uc.bankRepo.GetLedgerBalance(ctx, in.TenantID, stmt.BankAccountID, stmt.PeriodEnd)
	if err != nil {
		return nil, err
	}

	// 3) محاسبه matched و unmatched
	allTxs, err := uc.bankRepo.ListTransactions(ctx, in.TenantID, in.StatementID, nil)
	if err != nil {
		return nil, err
	}

	var totalMatched, totalUnmatched decimal.Decimal
	for _, tx := range allTxs {
		amount := tx.DebitAmount.Add(tx.CreditAmount)
		switch tx.MatchStatus {
		case domain.BankMatchMatched, domain.BankMatchIgnored:
			totalMatched = totalMatched.Add(amount)
		case domain.BankMatchUnmatched, domain.BankMatchPartial:
			totalUnmatched = totalUnmatched.Add(amount)
		}
	}

	// 4) ایجاد reconciliation record
	userID := in.UserID
	rec := &domain.BankReconciliation{
		TenantID:             in.TenantID,
		BankAccountID:        stmt.BankAccountID,
		StatementID:          in.StatementID,
		ReconciliationDate:   time.Now(),
		BankClosingBalance:   stmt.ClosingBalance,
		LedgerClosingBalance: ledgerBalance,
		Difference:           stmt.ClosingBalance.Sub(ledgerBalance),
		TotalMatched:         totalMatched,
		TotalUnmatched:       totalUnmatched,
		Notes:                in.Notes,
		Status:               "completed",
		CreatedBy:            &userID,
	}

	if err := uc.bankRepo.CreateReconciliation(ctx, rec); err != nil {
		return nil, err
	}

	// 5) تغییر وضعیت statement → reconciled
	if err := uc.bankRepo.SetStatementStatus(ctx, in.TenantID, in.StatementID, domain.BankStatementReconciled); err != nil {
		// اگر شکست خورد، rollback خیلی پیچیده — فعلاً warning
		return rec, err
	}

	return rec, nil
}

func (uc *CRUDUseCase) ListReconciliations(
	ctx context.Context, tenantID, bankAccountID uuid.UUID,
) ([]*domain.BankReconciliation, error) {
	return uc.bankRepo.ListReconciliations(ctx, tenantID, bankAccountID)
}

func (uc *CRUDUseCase) GetLedgerBalance(
	ctx context.Context, tenantID, bankAccountID uuid.UUID, asOf time.Time,
) (decimal.Decimal, error) {
	return uc.bankRepo.GetLedgerBalance(ctx, tenantID, bankAccountID, asOf)
}
