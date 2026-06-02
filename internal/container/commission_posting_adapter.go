package container

import (
	"context"
	"time"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	commissionuc "github.com/saas-accounting/backend/internal/agents/usecase/commission"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// commissionPostingAdapter — ساخت journal entry برای lifecycle کمیسیون
//
// Approve: Dr commission_expense / Cr commission_payable
// Pay:     Dr commission_payable / Cr cash
//
// نیاز به: sales_settings (commission_expense_account_id, commission_payable_account_id)
// و فعلیت‌های journal (createDraft, promoteTemp, postFinal)
type commissionPostingAdapter struct {
	salesSettings salesdomain.SettingsRepository
	fiscalYears   accdomain.FiscalYearRepository
	createDraft   *accjournal.CreateDraftUseCase
	promoteTemp   *accjournal.PromoteToTempUseCase
	postFinal     *accjournal.PostFinalUseCase
}

// compile-time assertion
var _ commissionuc.PostingIntegration = (*commissionPostingAdapter)(nil)

// resolveActiveFiscalYear — سال مالی فعال tenant را برمی‌گرداند
// (commission ها به سال مالی فعلی نسبت داده می‌شوند، نه تاریخ فاکتور)
func (a *commissionPostingAdapter) resolveActiveFiscalYear(
	ctx context.Context, tenantID uuid.UUID,
) (*accdomain.FiscalYear, error) {
	fy, err := a.fiscalYears.GetActive(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if fy == nil {
		return nil, apperror.New("NO_OPEN_FISCAL_YEAR",
			"هیچ سال مالی بازی برای ثبت سند کمیسیون وجود ندارد", 400)
	}
	if !fy.IsOpen() {
		return nil, apperror.New("FISCAL_YEAR_CLOSED",
			"سال مالی فعلی بسته است", 400)
	}
	return fy, nil
}

// PostCommissionApproval — Dr هزینه کمیسیون / Cr کمیسیون قابل پرداخت
func (a *commissionPostingAdapter) PostCommissionApproval(
	ctx context.Context,
	tenantID, commissionID, agentID, salesDocumentID, userID uuid.UUID,
	amount decimal.Decimal,
	description string,
) (*uuid.UUID, error) {
	settings, err := a.salesSettings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if settings.CommissionExpenseAccountID == nil || settings.CommissionPayableAccountID == nil {
		// تنظیمات حساب کامل نیست → خطا بدهیم تا کاربر متوجه شود
		return nil, apperror.New("MISSING_COMMISSION_ACCOUNTS",
			"حساب «هزینه کمیسیون» و «کمیسیون قابل پرداخت» در تنظیمات فروش تعریف نشده است", 400)
	}

	fy, err := a.resolveActiveFiscalYear(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	lines := []accdomain.CreateLineInput{
		{
			AccountID:   *settings.CommissionExpenseAccountID,
			Description: description,
			Debit:       amount,
			Credit:      decimal.Zero,
		},
		{
			AccountID:   *settings.CommissionPayableAccountID,
			Description: description,
			Debit:       decimal.Zero,
			Credit:      amount,
		},
	}

	cid := commissionID
	now := time.Now()
	// EntryDate: time.Now ولی clamp به fiscal year range
	if now.Before(fy.StartDate) {
		now = fy.StartDate
	}
	if now.After(fy.EndDate) {
		now = fy.EndDate
	}
	input := &accdomain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       now,
		Description:     description,
		ReferenceNumber: "COMM-APPROVE-" + commissionID.String()[:8],
		Source:          accdomain.SourceEvent,
		SourceRef:       &cid,
		Lines:           lines,
	}

	entry, err := a.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, err
	}

	if settings.AutoPostJournal {
		if err := a.promoteTemp.Execute(ctx, tenantID, entry.ID, userID); err != nil {
			return &entry.ID, err
		}
		if err := a.postFinal.Execute(ctx, tenantID, entry.ID, userID); err != nil {
			return &entry.ID, err
		}
	}
	return &entry.ID, nil
}

// PostCommissionPayment — Dr کمیسیون قابل پرداخت / Cr صندوق/بانک
func (a *commissionPostingAdapter) PostCommissionPayment(
	ctx context.Context,
	tenantID, commissionID, agentID, userID uuid.UUID,
	amount decimal.Decimal,
	cashAccountID uuid.UUID,
	description string,
) (*uuid.UUID, error) {
	settings, err := a.salesSettings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if settings.CommissionPayableAccountID == nil {
		return nil, apperror.New("MISSING_COMMISSION_PAYABLE_ACCOUNT",
			"حساب «کمیسیون قابل پرداخت» در تنظیمات فروش تعریف نشده است", 400)
	}

	fy, err := a.resolveActiveFiscalYear(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	lines := []accdomain.CreateLineInput{
		{
			AccountID:   *settings.CommissionPayableAccountID,
			Description: description,
			Debit:       amount,
			Credit:      decimal.Zero,
		},
		{
			AccountID:   cashAccountID,
			Description: description,
			Debit:       decimal.Zero,
			Credit:      amount,
		},
	}

	cid := commissionID
	now := time.Now()
	if now.Before(fy.StartDate) {
		now = fy.StartDate
	}
	if now.After(fy.EndDate) {
		now = fy.EndDate
	}
	input := &accdomain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       now,
		Description:     description,
		ReferenceNumber: "COMM-PAY-" + commissionID.String()[:8],
		Source:          accdomain.SourceEvent,
		SourceRef:       &cid,
		Lines:           lines,
	}

	entry, err := a.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, err
	}

	if settings.AutoPostJournal {
		if err := a.promoteTemp.Execute(ctx, tenantID, entry.ID, userID); err != nil {
			return &entry.ID, err
		}
		if err := a.postFinal.Execute(ctx, tenantID, entry.ID, userID); err != nil {
			return &entry.ID, err
		}
	}
	return &entry.ID, nil
}
