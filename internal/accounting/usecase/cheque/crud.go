// Package cheque — مدیریت چک با ثبت خودکار سند ژورنال
//
// منطق ثبت ژورنال per event:
//
// === RECEIVED (دریافتی از مشتری) ===
// receive: مشتری چک می‌دهد در ازای بدهی
//   Dr. اسناد دریافتنی (notes_receivable)    ← دارایی +
//      Cr. حساب مشتری                          ← مطالبات -
//   (این event معمولاً موقع ایجاد چک با create به‌صورت دستی توسط کاربر زده می‌شود
//    یا از فاکتور فروش)
//
// deposit: چک به بانک سپرده می‌شود
//   Dr. اسناد در جریان وصول (in_collection)   ← دارایی +
//      Cr. اسناد دریافتنی                       ← دارایی -
//
// clear (received): چک وصول شد
//   Dr. بانک                                  ← دارایی +
//      Cr. اسناد در جریان وصول (اگر deposited بود) یا اسناد دریافتنی (اگر in_hand بود)
//
// bounce (received): چک برگشت خورد
//   Dr. حساب مشتری (بدهی بازمی‌گردد)
//      Cr. اسناد دریافتنی یا اسناد در جریان وصول
//
// endorse: ظهرنویسی به تامین‌کننده دیگر
//   Dr. حساب تامین‌کننده                       ← بدهی به او کاهش
//      Cr. اسناد دریافتنی                       ← دارایی کاهش
//
// === ISSUED (پرداختی به تامین‌کننده) ===
// issue: صدور چک
//   Dr. حساب تامین‌کننده                       ← بدهی به او کاهش
//      Cr. اسناد پرداختنی (notes_payable)        ← بدهی ما +
//
// clear (issued): چک از حساب ما کسر شد
//   Dr. اسناد پرداختنی                          ← بدهی ما -
//      Cr. بانک                                  ← دارایی -
//
// bounce (issued): چک ما برگشت خورد
//   Dr. اسناد پرداختنی                          ← بدهی ما -
//      Cr. حساب تامین‌کننده                       ← بدهی به او بازمی‌گردد
//   (+ کارمزد برگشت اگر باشد)
//
// cancel: ابطال چک
//   Dr. اسناد پرداختنی
//      Cr. حساب تامین‌کننده

package cheque

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	cheques     domain.ChequeRepository
	bankRepo    domain.BankRepository
	accounts    domain.AccountRepository
	fiscalYears domain.FiscalYearRepository
	createDraft *journal.CreateDraftUseCase
	promoteTemp *journal.PromoteToTempUseCase
	postFinal   *journal.PostFinalUseCase
}

func NewCRUDUseCase(
	c domain.ChequeRepository,
	b domain.BankRepository,
	a domain.AccountRepository,
	fy domain.FiscalYearRepository,
	createDraft *journal.CreateDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
) *CRUDUseCase {
	return &CRUDUseCase{
		cheques: c, bankRepo: b, accounts: a, fiscalYears: fy,
		createDraft: createDraft, promoteTemp: promoteTemp, postFinal: postFinal,
	}
}

// ── Helpers ─────────────────────────────────────────────────────

func (uc *CRUDUseCase) findActiveFiscalYear(ctx context.Context, tenantID uuid.UUID, asOf time.Time) (uuid.UUID, error) {
	fys, err := uc.fiscalYears.List(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, fy := range fys {
		if fy.Status == domain.FYOpen &&
			!asOf.Before(fy.StartDate) && !asOf.After(fy.EndDate) {
			return fy.ID, nil
		}
	}
	return uuid.Nil, apperror.New("NO_OPEN_FY",
		"سال مالی باز برای این تاریخ یافت نشد", 400)
}

// getOrFailSettings — تنظیمات با چک حساب‌های پیش‌فرض
func (uc *CRUDUseCase) getOrFailSettings(
	ctx context.Context, tenantID uuid.UUID, direction domain.ChequeDirection,
) (*domain.ChequeSettings, error) {
	settings, err := uc.cheques.GetSettings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if direction == domain.ChequeReceived && settings.NotesReceivableAccountID == nil {
		return nil, apperror.New("MISSING_NOTES_RECEIVABLE",
			"حساب «اسناد دریافتنی» در تنظیمات چک تعریف نشده است", 400)
	}
	if direction == domain.ChequeIssued && settings.NotesPayableAccountID == nil {
		return nil, apperror.New("MISSING_NOTES_PAYABLE",
			"حساب «اسناد پرداختنی» در تنظیمات چک تعریف نشده است", 400)
	}
	return settings, nil
}

// CreateAndPostEntry — می‌سازد، promote و post به final
func (uc *CRUDUseCase) createAndPostEntry(
	ctx context.Context, tenantID, fyID uuid.UUID, entryDate time.Time,
	description string, lines []domain.CreateLineInput, userID uuid.UUID,
) (*domain.JournalEntry, error) {
	je, err := uc.createDraft.Execute(ctx, &domain.CreateJournalInput{
		TenantID: tenantID, FiscalYearID: fyID,
		EntryDate: entryDate, Description: description,
		Source: domain.SourceAuto, Lines: lines,
	}, userID)
	if err != nil {
		return nil, err
	}
	if err := uc.promoteTemp.Execute(ctx, tenantID, je.ID, userID); err != nil {
		return nil, err
	}
	if err := uc.postFinal.Execute(ctx, tenantID, je.ID, userID); err != nil {
		return nil, err
	}
	return je, nil
}

// ── Create ──────────────────────────────────────────────────────

// Create فقط چک را ثبت می‌کند — بدون صدور سند خودکار
// چون معمولاً چک از قبل در سند فاکتور ثبت شده
func (uc *CRUDUseCase) Create(
	ctx context.Context, in *domain.CreateChequeInput,
) (*domain.Cheque, error) {
	// validation
	if strings.TrimSpace(in.ChequeNumber) == "" {
		return nil, apperror.New("CHEQUE_NUMBER_REQUIRED", "شماره چک الزامی است", 400)
	}
	if !in.Amount.IsPositive() {
		return nil, apperror.New("AMOUNT_INVALID", "مبلغ باید مثبت باشد", 400)
	}
	if in.DueDate.Before(in.IssueDate) {
		return nil, apperror.New("INVALID_DATE",
			"تاریخ سررسید نمی‌تواند قبل از تاریخ صدور باشد", 400)
	}
	if strings.TrimSpace(in.BankName) == "" {
		return nil, apperror.New("BANK_NAME_REQUIRED", "نام بانک الزامی است", 400)
	}
	if strings.TrimSpace(in.CounterpartyName) == "" {
		return nil, apperror.New("COUNTERPARTY_REQUIRED", "نام طرف معامله الزامی است", 400)
	}

	// تنظیمات (default account)
	settings, err := uc.cheques.GetSettings(ctx, in.TenantID)
	if err == nil {
		if in.NotesAccountID == nil {
			if in.Direction == domain.ChequeReceived {
				in.NotesAccountID = settings.NotesReceivableAccountID
			} else {
				in.NotesAccountID = settings.NotesPayableAccountID
			}
		}
	}

	cheque, err := uc.cheques.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// ثبت event ایجاد
	var initialEvent domain.ChequeEventType
	if in.Direction == domain.ChequeReceived {
		initialEvent = domain.ChequeEventReceive
	} else {
		initialEvent = domain.ChequeEventIssue
	}
	userID := in.CreatedBy
	_ = uc.cheques.CreateEvent(ctx, &domain.ChequeEvent{
		TenantID:    in.TenantID,
		ChequeID:    cheque.ID,
		EventType:   initialEvent,
		EventDate:   in.IssueDate,
		Description: "ثبت اولیه چک",
		CreatedBy:   &userID,
	})

	return cheque, nil
}

func (uc *CRUDUseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Cheque, error) {
	return uc.cheques.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateChequeInput,
) (*domain.Cheque, error) {
	return uc.cheques.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.cheques.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.ChequeListFilters,
) ([]*domain.Cheque, error) {
	return uc.cheques.List(ctx, tenantID, filters)
}

func (uc *CRUDUseCase) ListEvents(
	ctx context.Context, tenantID, chequeID uuid.UUID,
) ([]*domain.ChequeEvent, error) {
	return uc.cheques.ListEvents(ctx, tenantID, chequeID)
}

func (uc *CRUDUseCase) GetStats(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.ChequeStats, error) {
	return uc.cheques.GetStats(ctx, tenantID)
}

func (uc *CRUDUseCase) GetCalendar(
	ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time,
) ([]*domain.Cheque, error) {
	return uc.cheques.GetCalendar(ctx, tenantID, fromDate, toDate)
}

func (uc *CRUDUseCase) GetSettings(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.ChequeSettings, error) {
	return uc.cheques.GetSettings(ctx, tenantID)
}

func (uc *CRUDUseCase) UpdateSettings(
	ctx context.Context, tenantID uuid.UUID, s *domain.ChequeSettings,
) error {
	return uc.cheques.UpdateSettings(ctx, tenantID, s)
}

// ════════════════════════════════════════════════════════════════
// Operations — هر کدام: تغییر وضعیت + سند ژورنال + event
// ════════════════════════════════════════════════════════════════

// Deposit — واگذاری چک دریافتی به بانک
func (uc *CRUDUseCase) Deposit(
	ctx context.Context, in domain.DepositChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeReceived {
		return nil, nil, apperror.New("WRONG_DIRECTION",
			"فقط چک‌های دریافتی قابل واگذاری به بانک هستند", 400)
	}
	if cheque.Status != domain.ChequeStatusInHand {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «در دست» قابل سپرده‌گذاری هستند", 409)
	}

	// چک bank_account
	bankAcc, err := uc.bankRepo.GetAccount(ctx, in.TenantID, in.BankAccountID)
	if err != nil {
		return nil, nil, apperror.New("BANK_ACCOUNT_NOT_FOUND", "حساب بانکی یافت نشد", 400)
	}

	settings, err := uc.getOrFailSettings(ctx, in.TenantID, domain.ChequeReceived)
	if err != nil {
		return nil, nil, err
	}
	if settings.NotesInCollectionAccountID == nil {
		return nil, nil, apperror.New("MISSING_IN_COLLECTION",
			"حساب «اسناد در جریان وصول» در تنظیمات چک تعریف نشده است", 400)
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// سند: Dr. در جریان وصول   Cr. اسناد دریافتنی
	lines := []domain.CreateLineInput{
		{
			AccountID:   *settings.NotesInCollectionAccountID,
			Description: fmt.Sprintf("واگذاری چک شماره %s به %s", cheque.ChequeNumber, bankAcc.BankName),
			Debit:       cheque.Amount,
		},
		{
			AccountID:   *cheque.NotesAccountID, // اسناد دریافتنی
			Description: fmt.Sprintf("واگذاری چک شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("واگذاری چک شماره %s به بانک %s", cheque.ChequeNumber, bankAcc.BankName),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	// به‌روزرسانی status
	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusDeposited); err != nil {
		return nil, nil, err
	}

	// event
	bankAccID := in.BankAccountID
	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventDeposit, EventDate: in.EventDate,
		RelatedBankAccountID: &bankAccID,
		JournalEntryID:       &je.ID,
		Description:          fmt.Sprintf("واگذاری به %s", bankAcc.BankName),
		CreatedBy:            &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// ClearReceived — چک دریافتی وصول شد
func (uc *CRUDUseCase) ClearReceived(
	ctx context.Context, in domain.ClearChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeReceived {
		return nil, nil, apperror.New("WRONG_DIRECTION", "این چک پرداختی است", 400)
	}
	if cheque.Status != domain.ChequeStatusInHand && cheque.Status != domain.ChequeStatusDeposited {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «در دست» یا «نزد بانک» قابل وصول هستند", 409)
	}

	bankAcc, err := uc.bankRepo.GetAccount(ctx, in.TenantID, in.BankAccountID)
	if err != nil {
		return nil, nil, err
	}

	settings, err := uc.getOrFailSettings(ctx, in.TenantID, domain.ChequeReceived)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// تعیین حساب طرف بدهکار
	var creditAccountID uuid.UUID
	if cheque.Status == domain.ChequeStatusDeposited {
		creditAccountID = *settings.NotesInCollectionAccountID
	} else {
		creditAccountID = *cheque.NotesAccountID // اسناد دریافتنی
	}

	// سند: Dr. بانک   Cr. اسناد در جریان وصول یا اسناد دریافتنی
	lines := []domain.CreateLineInput{
		{
			AccountID:   bankAcc.LedgerAccountID,
			Description: fmt.Sprintf("وصول چک شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID:   creditAccountID,
			Description: fmt.Sprintf("وصول چک شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("وصول چک دریافتی شماره %s — %s", cheque.ChequeNumber, cheque.CounterpartyName),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusCleared); err != nil {
		return nil, nil, err
	}

	bankAccID := in.BankAccountID
	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventClearReceived, EventDate: in.EventDate,
		RelatedBankAccountID: &bankAccID,
		JournalEntryID:       &je.ID,
		Description:          fmt.Sprintf("وصول از %s", bankAcc.BankName),
		CreatedBy:            &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// BounceReceived — چک دریافتی برگشت خورد
func (uc *CRUDUseCase) BounceReceived(
	ctx context.Context, in domain.BounceChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeReceived {
		return nil, nil, apperror.New("WRONG_DIRECTION", "این چک پرداختی است", 400)
	}
	if cheque.Status != domain.ChequeStatusInHand && cheque.Status != domain.ChequeStatusDeposited {
		return nil, nil, apperror.New("WRONG_STATUS",
			"چک در وضعیت قابل برگشت نیست", 409)
	}

	settings, err := uc.getOrFailSettings(ctx, in.TenantID, domain.ChequeReceived)
	if err != nil {
		return nil, nil, err
	}

	if cheque.CounterpartyID == nil {
		return nil, nil, apperror.New("NO_COUNTERPARTY",
			"چک به یک مشتری متصل نیست — برگشت قابل ثبت نیست", 400)
	}

	// نیاز به حساب مشتری — از روی floating_sub
	// در این طراحی فرض می‌کنیم customer دارای ledger_account پیش‌فرض است
	// راه ساده: از همان notes_account برمی‌گردانیم به علاوه عودت به مشتری
	customerAccountID, err := uc.getCustomerAccountID(ctx, in.TenantID, *cheque.CounterpartyID)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	var creditAccountID uuid.UUID
	if cheque.Status == domain.ChequeStatusDeposited {
		creditAccountID = *settings.NotesInCollectionAccountID
	} else {
		creditAccountID = *cheque.NotesAccountID
	}

	lines := []domain.CreateLineInput{
		{
			AccountID:   customerAccountID,
			Description: fmt.Sprintf("برگشت چک شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID:   creditAccountID,
			Description: fmt.Sprintf("برگشت چک شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("برگشت چک شماره %s — دلیل: %s", cheque.ChequeNumber, in.Reason),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusBounced); err != nil {
		return nil, nil, err
	}

	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventBounceReceived, EventDate: in.EventDate,
		JournalEntryID: &je.ID,
		Reason:         in.Reason, FeeAmount: in.FeeAmount,
		Description: fmt.Sprintf("برگشت — %s", in.Reason),
		CreatedBy:   &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// Endorse — ظهرنویسی چک دریافتی به تامین‌کننده
func (uc *CRUDUseCase) Endorse(
	ctx context.Context, in domain.EndorseChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeReceived {
		return nil, nil, apperror.New("WRONG_DIRECTION", "ظهرنویسی فقط برای چک دریافتی", 400)
	}
	if cheque.Status != domain.ChequeStatusInHand {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «در دست» قابل ظهرنویسی هستند", 409)
	}

	// نیاز به حساب تامین‌کننده
	supplierAccountID, err := uc.getCustomerAccountID(ctx, in.TenantID, in.CounterpartyID)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// Dr. تامین‌کننده   Cr. اسناد دریافتنی
	lines := []domain.CreateLineInput{
		{
			AccountID: supplierAccountID,

			Description: fmt.Sprintf("ظهرنویسی چک شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID:   *cheque.NotesAccountID,
			Description: fmt.Sprintf("ظهرنویسی چک شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("ظهرنویسی چک شماره %s", cheque.ChequeNumber),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusEndorsed); err != nil {
		return nil, nil, err
	}

	cpID := in.CounterpartyID
	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventEndorse, EventDate: in.EventDate,
		RelatedCounterpartyID: &cpID,
		JournalEntryID:        &je.ID,
		CreatedBy:             &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// ClearIssued — چک پرداختی از حساب ما کسر شد
func (uc *CRUDUseCase) ClearIssued(
	ctx context.Context, in domain.ClearChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeIssued {
		return nil, nil, apperror.New("WRONG_DIRECTION", "این چک دریافتی است", 400)
	}
	if cheque.Status != domain.ChequeStatusIssued {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «صادر شده» قابل وصول هستند", 409)
	}

	// از حساب چک خودمان کسر می‌شود
	bankAccID := in.BankAccountID
	if cheque.BankAccountID != nil {
		bankAccID = *cheque.BankAccountID
	}
	bankAcc, err := uc.bankRepo.GetAccount(ctx, in.TenantID, bankAccID)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// Dr. اسناد پرداختنی   Cr. بانک
	lines := []domain.CreateLineInput{
		{
			AccountID:   *cheque.NotesAccountID,
			Description: fmt.Sprintf("وصول چک پرداختی شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID:   bankAcc.LedgerAccountID,
			Description: fmt.Sprintf("کسر چک شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("پرداخت چک شماره %s — %s", cheque.ChequeNumber, cheque.CounterpartyName),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusCleared); err != nil {
		return nil, nil, err
	}

	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventClearIssued, EventDate: in.EventDate,
		RelatedBankAccountID: &bankAccID,
		JournalEntryID:       &je.ID,
		CreatedBy:            &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// BounceIssued — چک ما برگشت خورد (موجودی کافی نبود)
func (uc *CRUDUseCase) BounceIssued(
	ctx context.Context, in domain.BounceChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeIssued {
		return nil, nil, apperror.New("WRONG_DIRECTION", "این چک دریافتی است", 400)
	}
	if cheque.Status != domain.ChequeStatusIssued {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «صادر شده» قابل برگشت هستند", 409)
	}

	if cheque.CounterpartyID == nil {
		return nil, nil, apperror.New("NO_COUNTERPARTY",
			"چک به یک تامین‌کننده متصل نیست", 400)
	}

	supplierAccountID, err := uc.getCustomerAccountID(ctx, in.TenantID, *cheque.CounterpartyID)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// Dr. اسناد پرداختنی   Cr. تامین‌کننده (بدهی بازمی‌گردد)
	lines := []domain.CreateLineInput{
		{
			AccountID:   *cheque.NotesAccountID,
			Description: fmt.Sprintf("برگشت چک پرداختی شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID: supplierAccountID,

			Description: fmt.Sprintf("برگشت چک پرداختی شماره %s", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	// کارمزد برگشت در صورت وجود
	if in.FeeAmount.IsPositive() {
		// نیاز به حساب هزینه — استفاده از حساب پرداختنی فعلاً
		// (در نسخه بعدی می‌توان حساب جداگانه‌ای ساخت)
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("برگشت چک پرداختی شماره %s — %s", cheque.ChequeNumber, in.Reason),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusBounced); err != nil {
		return nil, nil, err
	}

	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventBounceIssued, EventDate: in.EventDate,
		JournalEntryID: &je.ID,
		Reason:         in.Reason, FeeAmount: in.FeeAmount,
		CreatedBy: &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// CancelIssued — ابطال چک صادره
func (uc *CRUDUseCase) CancelIssued(
	ctx context.Context, in domain.CancelChequeInput,
) (*domain.ChequeEvent, *domain.JournalEntry, error) {
	cheque, err := uc.cheques.GetByID(ctx, in.TenantID, in.ChequeID)
	if err != nil {
		return nil, nil, err
	}

	if cheque.Direction != domain.ChequeIssued {
		return nil, nil, apperror.New("WRONG_DIRECTION", "این چک دریافتی است", 400)
	}
	if cheque.Status != domain.ChequeStatusIssued {
		return nil, nil, apperror.New("WRONG_STATUS",
			"فقط چک‌های «صادر شده» قابل ابطال هستند", 409)
	}

	if cheque.CounterpartyID == nil {
		return nil, nil, apperror.New("NO_COUNTERPARTY",
			"چک به یک تامین‌کننده متصل نیست", 400)
	}

	supplierAccountID, err := uc.getCustomerAccountID(ctx, in.TenantID, *cheque.CounterpartyID)
	if err != nil {
		return nil, nil, err
	}

	fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.EventDate)
	if err != nil {
		return nil, nil, err
	}

	// Dr. اسناد پرداختنی   Cr. تامین‌کننده
	lines := []domain.CreateLineInput{
		{
			AccountID:   *cheque.NotesAccountID,
			Description: fmt.Sprintf("ابطال چک شماره %s", cheque.ChequeNumber),
			Debit:       cheque.Amount,
		},
		{
			AccountID: supplierAccountID,

			Description: fmt.Sprintf("ابطال چک شماره %s — بدهی بازمی‌گردد", cheque.ChequeNumber),
			Credit:      cheque.Amount,
		},
	}

	je, err := uc.createAndPostEntry(ctx, in.TenantID, fyID, in.EventDate,
		fmt.Sprintf("ابطال چک شماره %s — %s", cheque.ChequeNumber, in.Reason),
		lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	if err := uc.cheques.UpdateStatus(ctx, in.TenantID, in.ChequeID, domain.ChequeStatusCancelled); err != nil {
		return nil, nil, err
	}

	evt := &domain.ChequeEvent{
		TenantID: in.TenantID, ChequeID: in.ChequeID,
		EventType: domain.ChequeEventCancel, EventDate: in.EventDate,
		JournalEntryID: &je.ID,
		Reason:         in.Reason,
		CreatedBy:      &in.UserID,
	}
	if err := uc.cheques.CreateEvent(ctx, evt); err != nil {
		return nil, nil, err
	}
	return evt, je, nil
}

// ── Helper: یافتن حساب ledger مرتبط با یک floating_sub ───────

// در طراحی floating_subs، هر sub می‌تواند به یک یا چند ledger متصل شود
// منطق ساده: از روی last journal_line که این sub در آن استفاده شده، حساب را برمی‌داریم
func (uc *CRUDUseCase) getCustomerAccountID(
	ctx context.Context, tenantID, subID uuid.UUID,
) (uuid.UUID, error) {
	return uc.cheques.FindLastAccountForSub(ctx, tenantID, subID)
}
