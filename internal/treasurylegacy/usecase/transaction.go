package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/saas-accounting/backend/internal/treasurylegacy/posting"
	"github.com/shopspring/decimal"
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

func (uc *TransactionUseCase) MarkReconciled(ctx context.Context, id, tenantID uuid.UUID, ref string) error {
	if _, err := uc.repo.GetByID(ctx, id, tenantID); err != nil {
		return err
	}
	return uc.repo.MarkReconciled(ctx, id, ref)
}

func (uc *TransactionUseCase) UnmarkReconciled(ctx context.Context, id, tenantID uuid.UUID) error {
	if _, err := uc.repo.GetByID(ctx, id, tenantID); err != nil {
		return err
	}
	return uc.repo.UnmarkReconciled(ctx, id)
}

// ── Internal Transfer Use Case ───────────────────────────────

type TransferUseCase struct {
	transferRepo domain.InternalTransferRepository
	txRepo       domain.TreasuryTransactionRepository
	posting      *posting.Engine
}

func NewTransferUseCase(
	tr domain.InternalTransferRepository,
	tx domain.TreasuryTransactionRepository,
	p *posting.Engine,
) *TransferUseCase {
	return &TransferUseCase{transferRepo: tr, txRepo: tx, posting: p}
}

func (uc *TransferUseCase) Create(ctx context.Context, in *domain.CreateInternalTransferInput) (*domain.InternalTransfer, error) {
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ انتقال باید مثبت باشد", 400)
	}
	if in.Fee.IsNegative() {
		return nil, apperror.New("INVALID_FEE", "کارمزد نمی‌تواند منفی باشد", 400)
	}
	// from != to
	if in.FromType == in.ToType {
		if in.FromType == domain.AccountCashBox && in.FromCashBoxID != nil && in.ToCashBoxID != nil &&
			*in.FromCashBoxID == *in.ToCashBoxID {
			return nil, apperror.New("SAME_ACCOUNT", "حساب مبدا و مقصد یکسان است", 400)
		}
		if in.FromType == domain.AccountBank && in.FromBankID != nil && in.ToBankID != nil &&
			*in.FromBankID == *in.ToBankID {
			return nil, apperror.New("SAME_ACCOUNT", "حساب مبدا و مقصد یکسان است", 400)
		}
	}

	num, err := uc.transferRepo.NextNumber(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if in.Method == "" {
		in.Method = domain.MethodTransfer
	}

	t := &domain.InternalTransfer{
		TenantID:       in.TenantID,
		FiscalYearID:   in.FiscalYearID,
		TransferNumber: num,
		TransferDate:   in.TransferDate,
		FromType:       in.FromType,
		FromCashBoxID:  in.FromCashBoxID,
		FromBankID:     in.FromBankID,
		ToType:         in.ToType,
		ToCashBoxID:    in.ToCashBoxID,
		ToBankID:       in.ToBankID,
		Amount:         in.Amount,
		Fee:            in.Fee,
		FeeAccountID:   in.FeeAccountID,
		Method:         in.Method,
		Reference:      in.Reference,
		Description:    in.Description,
		CreatedBy:      in.CreatedBy,
	}

	if err := uc.transferRepo.Create(ctx, t); err != nil {
		return nil, err
	}

	// Create the two treasury_transactions (one OUT, one IN)
	outTx := &domain.TreasuryTransaction{
		TenantID:        in.TenantID,
		FiscalYearID:    in.FiscalYearID,
		TransactionDate: in.TransferDate,
		Direction:       domain.TreasuryOut,
		Method:          in.Method,
		AccountType:     in.FromType,
		CashBoxID:       in.FromCashBoxID,
		BankAccountID:   in.FromBankID,
		Amount:          in.Amount.Add(in.Fee),
		CurrencyCode:    "IRR",
		Reference:       in.Reference,
		Description:     "انتقال داخلی #" + intToStr(num) + " (خروج)",
		TransferID:      &t.ID,
		CreatedBy:       in.CreatedBy,
	}
	outNum, _ := uc.txRepo.NextNumber(ctx, in.TenantID, in.FiscalYearID)
	outTx.TransactionNumber = outNum
	if err := uc.txRepo.Create(ctx, outTx); err != nil {
		return nil, err
	}

	inTx := &domain.TreasuryTransaction{
		TenantID:        in.TenantID,
		FiscalYearID:    in.FiscalYearID,
		TransactionDate: in.TransferDate,
		Direction:       domain.TreasuryIn,
		Method:          in.Method,
		AccountType:     in.ToType,
		CashBoxID:       in.ToCashBoxID,
		BankAccountID:   in.ToBankID,
		Amount:          in.Amount,
		CurrencyCode:    "IRR",
		Reference:       in.Reference,
		Description:     "انتقال داخلی #" + intToStr(num) + " (ورود)",
		TransferID:      &t.ID,
		CreatedBy:       in.CreatedBy,
	}
	inNum, _ := uc.txRepo.NextNumber(ctx, in.TenantID, in.FiscalYearID)
	inTx.TransactionNumber = inNum
	if err := uc.txRepo.Create(ctx, inTx); err != nil {
		return nil, err
	}

	// Link
	if err := uc.transferRepo.SetTransactionIDs(ctx, t.ID, outTx.ID, inTx.ID); err != nil {
		return nil, err
	}

	// Post journal entry
	journalID, err := uc.posting.PostTransfer(ctx, t, in.CreatedBy)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"انتقال ایجاد شد اما خطا در سند مالی: "+err.Error(), 500)
	}
	t.JournalEntryID = journalID
	_ = uc.transferRepo.SetJournalEntry(ctx, t.ID, *journalID)

	return t, nil
}

func (uc *TransferUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.InternalTransfer, error) {
	return uc.transferRepo.GetByID(ctx, id, tenantID)
}

func (uc *TransferUseCase) List(ctx context.Context, f *domain.ListTransfersFilter) ([]*domain.InternalTransfer, int64, error) {
	return uc.transferRepo.List(ctx, f)
}

func (uc *TransferUseCase) Void(ctx context.Context, id, tenantID, userID uuid.UUID, reason string) error {
	t, err := uc.transferRepo.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if t.IsVoided {
		return apperror.New("ALREADY_VOIDED", "انتقال قبلاً ابطال شده", 409)
	}

	// Reverse journal entry
	if t.JournalEntryID != nil {
		_, err = uc.posting.Reverse(ctx, tenantID, *t.JournalEntryID, userID, "ابطال انتقال: "+reason)
		if err != nil {
			return err
		}
	}

	// Void the two transactions too
	if t.OutTransactionID != nil {
		_ = uc.txRepo.MarkVoided(ctx, *t.OutTransactionID, userID, "ابطال انتقال "+intToStr(t.TransferNumber), nil)
	}
	if t.InTransactionID != nil {
		_ = uc.txRepo.MarkVoided(ctx, *t.InTransactionID, userID, "ابطال انتقال "+intToStr(t.TransferNumber), nil)
	}

	return uc.transferRepo.MarkVoided(ctx, id, userID, reason)
}

// ── Bank Statement Use Case ──────────────────────────────────

type StatementUseCase struct {
	repo   domain.BankStatementRepository
	txRepo domain.TreasuryTransactionRepository
}

func NewStatementUseCase(r domain.BankStatementRepository, txRepo domain.TreasuryTransactionRepository) *StatementUseCase {
	return &StatementUseCase{repo: r, txRepo: txRepo}
}

func (uc *StatementUseCase) Create(ctx context.Context, in *domain.CreateBankStatementInput) (*domain.BankStatement, error) {
	if in.PeriodStart.After(in.PeriodEnd) {
		return nil, apperror.New("INVALID_PERIOD", "بازه تاریخی نامعتبر است", 400)
	}

	s := &domain.BankStatement{
		TenantID:       in.TenantID,
		BankAccountID:  in.BankAccountID,
		StatementDate:  in.StatementDate,
		PeriodStart:    in.PeriodStart,
		PeriodEnd:      in.PeriodEnd,
		OpeningBalance: in.OpeningBalance,
		ClosingBalance: in.ClosingBalance,
		Notes:          in.Notes,
		CreatedBy:      in.CreatedBy,
	}
	for _, line := range in.Lines {
		s.Lines = append(s.Lines, &domain.BankStatementLine{
			LineDate:    line.LineDate,
			Description: line.Description,
			Reference:   line.Reference,
			Debit:       line.Debit,
			Credit:      line.Credit,
		})
	}

	if err := uc.repo.Create(ctx, s); err != nil {
		return nil, err
	}
	return s, nil
}

func (uc *StatementUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.BankStatement, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *StatementUseCase) ListByBank(ctx context.Context, tenantID, bankID uuid.UUID) ([]*domain.BankStatement, error) {
	return uc.repo.List(ctx, tenantID, bankID)
}

func (uc *StatementUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}

func (uc *StatementUseCase) MatchLine(ctx context.Context, lineID, txID, tenantID uuid.UUID) error {
	if _, err := uc.txRepo.GetByID(ctx, txID, tenantID); err != nil {
		return err
	}
	return uc.repo.MatchLine(ctx, lineID, txID)
}

func (uc *StatementUseCase) UnmatchLine(ctx context.Context, lineID uuid.UUID) error {
	return uc.repo.UnmatchLine(ctx, lineID)
}

// SuggestMatches — پیشنهاد تطبیق خودکار بر اساس مبلغ و تاریخ
func (uc *StatementUseCase) SuggestMatches(
	ctx context.Context,
	statementID, tenantID uuid.UUID,
) (map[uuid.UUID][]*domain.TreasuryTransaction, error) {
	stmt, err := uc.repo.GetByID(ctx, statementID, tenantID)
	if err != nil {
		return nil, err
	}

	// Load unreconciled transactions for this bank in the statement period
	from := stmt.PeriodStart
	to := stmt.PeriodEnd
	at := domain.AccountBank
	notRec := false
	notVoided := false

	txs, _, err := uc.txRepo.List(ctx, &domain.ListTreasuryTxFilter{
		TenantID:      tenantID,
		AccountType:   &at,
		BankAccountID: &stmt.BankAccountID,
		FromDate:      &from,
		ToDate:        &to,
		IsReconciled:  &notRec,
		IsVoided:      &notVoided,
		PerPage:       200,
	})
	if err != nil {
		return nil, err
	}

	suggestions := make(map[uuid.UUID][]*domain.TreasuryTransaction)
	for _, line := range stmt.Lines {
		if line.IsMatched {
			continue
		}
		var amount decimal.Decimal
		var direction domain.TreasuryDirection
		if line.Credit.IsPositive() {
			amount = line.Credit
			direction = domain.TreasuryIn
		} else if line.Debit.IsPositive() {
			amount = line.Debit
			direction = domain.TreasuryOut
		} else {
			continue
		}

		for _, tx := range txs {
			if tx.IsReconciled {
				continue
			}
			if tx.Direction != direction {
				continue
			}
			if !tx.Amount.Equal(amount) {
				continue
			}
			// تاریخ نزدیک — تا 7 روز اختلاف
			diff := tx.TransactionDate.Sub(line.LineDate).Hours() / 24
			if diff < 0 {
				diff = -diff
			}
			if diff > 7 {
				continue
			}
			suggestions[line.ID] = append(suggestions[line.ID], tx)
		}
	}
	return suggestions, nil
}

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
