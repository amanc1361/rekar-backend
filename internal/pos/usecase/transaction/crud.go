// Package transaction — مدیریت تراکنش‌های POS با ساخت خودکار سند ژورنال
//
// منطق سند per تراکنش (immediate, accrual basis):
//
//	Dr. طلب از POS [device floating_sub]   Cr. درآمد فروش POS
//
// در زمان reverse:
//
//	Dr. درآمد فروش POS                      Cr. طلب از POS [device]
package transaction

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo        domain.Repository
	fiscalYears accdomain.FiscalYearRepository
	dimTypes    accdomain.DimensionTypeRepository
	createDraft *journal.CreateDraftUseCase
	promoteTemp *journal.PromoteToTempUseCase
	postFinal   *journal.PostFinalUseCase
}

func New(
	repo domain.Repository,
	fiscalYears accdomain.FiscalYearRepository,
	dimTypes accdomain.DimensionTypeRepository,
	createDraft *journal.CreateDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
) *UseCase {
	return &UseCase{
		repo: repo, fiscalYears: fiscalYears, dimTypes: dimTypes,
		createDraft: createDraft, promoteTemp: promoteTemp, postFinal: postFinal,
	}
}

// ── Helpers ─────────────────────────────────────────────────────

func (uc *UseCase) findActiveFiscalYear(
	ctx context.Context, tenantID uuid.UUID, asOf time.Time,
) (uuid.UUID, error) {
	fys, err := uc.fiscalYears.List(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, fy := range fys {
		if fy.Status == accdomain.FYOpen &&
			!asOf.Before(fy.StartDate) && !asOf.After(fy.EndDate) {
			return fy.ID, nil
		}
	}
	return uuid.Nil, apperror.New("NO_OPEN_FY",
		"سال مالی باز برای این تاریخ یافت نشد", 400)
}

func (uc *UseCase) createAndPost(
	ctx context.Context, tenantID, fyID uuid.UUID, entryDate time.Time,
	description string, source accdomain.JournalSource, sourceRef *uuid.UUID,
	lines []accdomain.CreateLineInput, userID uuid.UUID,
) (*accdomain.JournalEntry, error) {
	je, err := uc.createDraft.Execute(ctx, &accdomain.CreateJournalInput{
		TenantID: tenantID, FiscalYearID: fyID,
		EntryDate: entryDate, Description: description,
		Source: source, SourceRef: sourceRef,
		Lines: lines,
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

// resolveAccounts — حساب طلب POS (per-device یا default) و حساب درآمد
func (uc *UseCase) resolveAccounts(
	ctx context.Context, tenantID uuid.UUID, device *domain.Device,
) (receivableID, revenueID uuid.UUID, err error) {
	// receivable: ابتدا از device، سپس از tenant_settings
	if device.ReceivableAccountID != nil {
		receivableID = *device.ReceivableAccountID
	} else {
		settings, sErr := uc.repo.GetSettings(ctx, tenantID)
		if sErr != nil {
			return uuid.Nil, uuid.Nil, sErr
		}
		if settings.ReceivableAccountID == nil {
			return uuid.Nil, uuid.Nil, apperror.New("MISSING_RECEIVABLE",
				"حساب «طلب از POS» در تنظیمات تعریف نشده است", 400)
		}
		receivableID = *settings.ReceivableAccountID
	}

	// revenue: از tenant_settings
	settings, sErr := uc.repo.GetSettings(ctx, tenantID)
	if sErr != nil {
		return uuid.Nil, uuid.Nil, sErr
	}
	if settings.RevenueAccountID == nil {
		return uuid.Nil, uuid.Nil, apperror.New("MISSING_REVENUE",
			"حساب «درآمد فروش POS» در تنظیمات تعریف نشده است", 400)
	}
	revenueID = *settings.RevenueAccountID
	return
}

// buildDeviceDimension — اگر device دارای floating_sub باشد، dimension اضافه می‌کند
func (uc *UseCase) buildDeviceDimension(
	ctx context.Context, tenantID uuid.UUID, device *domain.Device,
) []accdomain.LineDimensionInput {
	if device.FloatingSubID == nil {
		return nil
	}
	dimType, err := uc.dimTypes.GetByCode(ctx, tenantID, "pos_device")
	if err != nil {
		return nil
	}
	return []accdomain.LineDimensionInput{
		{DimensionTypeID: dimType.ID, FloatingSubID: *device.FloatingSubID},
	}
}

// ── Create ──────────────────────────────────────────────────────

func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateTransactionInput,
) (*domain.Transaction, error) {
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید مثبت باشد", 400)
	}
	device, err := uc.repo.GetDevice(ctx, in.TenantID, in.DeviceID)
	if err != nil {
		return nil, err
	}
	if !device.IsActive {
		return nil, apperror.New("DEVICE_INACTIVE",
			"دستگاه POS غیرفعال است", 400)
	}

	// fiscal year
	if in.FiscalYearID == uuid.Nil {
		fyID, err := uc.findActiveFiscalYear(ctx, in.TenantID, in.TransactionDate)
		if err != nil {
			return nil, err
		}
		in.FiscalYearID = fyID
	}

	// 1) ثبت تراکنش
	t, err := uc.repo.CreateTransaction(ctx, in)
	if err != nil {
		return nil, err
	}

	// 2) ساخت سند ژورنال
	receivableID, revenueID, err := uc.resolveAccounts(ctx, in.TenantID, device)
	if err != nil {
		// rollback transaction
		_ = uc.repo.DeleteTransaction(ctx, in.TenantID, t.ID)
		return nil, err
	}

	dims := uc.buildDeviceDimension(ctx, in.TenantID, device)
	desc := fmt.Sprintf("تراکنش POS — %s — %s", device.Name, in.ReferenceNumber)
	if in.ReferenceNumber == "" {
		desc = fmt.Sprintf("تراکنش POS — %s", device.Name)
	}
	lines := []accdomain.CreateLineInput{
		{
			AccountID:   receivableID,
			Description: desc,
			Debit:       t.Amount,
			Dimensions:  dims,
		},
		{
			AccountID:   revenueID,
			Description: desc,
			Credit:      t.Amount,
		},
	}

	je, err := uc.createAndPost(ctx, in.TenantID, in.FiscalYearID,
		in.TransactionDate, desc,
		accdomain.SourceAuto, &t.ID, lines, in.CreatedBy)
	if err != nil {
		// نگه‌داریم تراکنش اما warning
		return t, apperror.New("JOURNAL_FAILED",
			fmt.Sprintf("تراکنش ثبت شد ولی ساخت سند ناموفق بود: %s", err.Error()), 500)
	}

	// 3) به‌روزرسانی FK
	_ = uc.repo.UpdateTransactionJournal(ctx, in.TenantID, t.ID, &je.ID)
	t.JournalEntryID = &je.ID
	t.DocumentNumber = je.DocumentNumber
	return t, nil
}

// Get
func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Transaction, error) {
	return uc.repo.GetTransaction(ctx, tenantID, id)
}

// Update — فقط pending قابل ویرایش
func (uc *UseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateTransactionInput,
) (*domain.Transaction, error) {
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید مثبت باشد", 400)
	}
	return uc.repo.UpdateTransaction(ctx, tenantID, id, in)
}

// Delete
func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteTransaction(ctx, tenantID, id)
}

// List
func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, f domain.TransactionListFilters,
) ([]*domain.Transaction, int, error) {
	return uc.repo.ListTransactions(ctx, tenantID, f)
}

// Reverse — برگشت تراکنش (می‌سازد سند معکوس)
func (uc *UseCase) Reverse(
	ctx context.Context, in domain.ReverseTransactionInput,
) (*domain.Transaction, *accdomain.JournalEntry, error) {
	t, err := uc.repo.GetTransaction(ctx, in.TenantID, in.TransactionID)
	if err != nil {
		return nil, nil, err
	}

	if t.Status != domain.TxStatusPending && t.Status != domain.TxStatusSettled {
		return nil, nil, apperror.New("WRONG_STATUS",
			"تنها تراکنش‌های pending یا settled قابل برگشت هستند", 409)
	}
	if strings.TrimSpace(in.Reason) == "" {
		return nil, nil, apperror.New("MISSING_REASON",
			"دلیل برگشت الزامی است", 400)
	}

	device, err := uc.repo.GetDevice(ctx, in.TenantID, t.DeviceID)
	if err != nil {
		return nil, nil, err
	}

	receivableID, revenueID, err := uc.resolveAccounts(ctx, in.TenantID, device)
	if err != nil {
		return nil, nil, err
	}

	dims := uc.buildDeviceDimension(ctx, in.TenantID, device)

	// سند معکوس: Dr.درآمد Cr.طلب
	desc := fmt.Sprintf("برگشت تراکنش POS — %s — %s", device.Name, in.Reason)
	lines := []accdomain.CreateLineInput{
		{
			AccountID:   revenueID,
			Description: desc,
			Debit:       t.Amount,
		},
		{
			AccountID:   receivableID,
			Description: desc,
			Credit:      t.Amount,
			Dimensions:  dims,
		},
	}

	je, err := uc.createAndPost(ctx, in.TenantID, t.FiscalYearID,
		in.EventDate, desc,
		accdomain.SourceReversal, &t.ID, lines, in.UserID)
	if err != nil {
		return nil, nil, err
	}

	// به‌روزرسانی status + reversal_journal
	if err := uc.repo.UpdateTransactionStatus(ctx, in.TenantID, t.ID,
		domain.TxStatusReversed); err != nil {
		return nil, nil, err
	}
	_ = uc.repo.UpdateTransactionReversalJournal(ctx, in.TenantID, t.ID, &je.ID)
	t.Status = domain.TxStatusReversed
	t.ReversalJournalEntryID = &je.ID
	return t, je, nil
}
