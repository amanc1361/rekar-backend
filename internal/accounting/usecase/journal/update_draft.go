package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// UpdateDraftUseCase ویرایش سند draft یا temp
// قواعد:
//
//	draft: همه چیز قابل ویرایش
//	temp: قابل ویرایش (ولی شماره document تغییر نمی‌کند)
//	final/voided: غیرقابل ویرایش (باید reversal بزنی)
type UpdateDraftUseCase struct {
	journals    domain.JournalRepository
	accounts    domain.AccountRepository
	tafsilis    domain.TafsiliRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewUpdateDraftUseCase(
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	tafsilis domain.TafsiliRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *UpdateDraftUseCase {
	return &UpdateDraftUseCase{
		journals: journals, accounts: accounts, tafsilis: tafsilis,
		fiscalYears: fiscalYears, audit: audit,
	}
}

func (uc *UpdateDraftUseCase) Execute(
	ctx context.Context,
	tenantID, entryID uuid.UUID,
	in *domain.CreateJournalInput,
	userID uuid.UUID,
) (*domain.JournalEntry, error) {
	existing, err := uc.journals.GetByID(ctx, tenantID, entryID)
	if err != nil {
		return nil, err
	}

	if err := ensureEngineVoucherConfirmed(ctx, existing, "ویرایش"); err != nil {
		return nil, err
	}
	if !existing.IsEditable() {
		return nil, apperror.New("ENTRY_NOT_EDITABLE",
			"این سند نهایی یا ابطال‌شده است — به‌جای آن سند برگشتی صادر کنید", 400)
	}

	// چک سال مالی
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, existing.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if !fy.IsOpen() {
		return nil, apperror.New("FISCAL_YEAR_CLOSED",
			"سال مالی بسته است", 400)
	}
	if in.EntryDate.Before(fy.StartDate) || in.EntryDate.After(fy.EndDate) {
		return nil, apperror.New("ENTRY_DATE_OUT_OF_RANGE",
			"تاریخ سند خارج از بازه‌ی سال مالی است", 400)
	}

	// validate
	if err := validateLines(ctx, uc.accounts, uc.tafsilis, tenantID, in.Lines, rulesFor(existing.Source)); err != nil {
		return nil, err
	}

	in.FiscalYearID = existing.FiscalYearID // مطمئن شویم تغییر نمی‌کند
	in.TenantID = tenantID

	updated, err := uc.journals.Update(ctx, tenantID, entryID, in, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   entryID,
		Action:     "update",
		UserID:     userID,
		Before: map[string]any{
			"description": existing.Description,
			"total_debit": existing.TotalDebit.String(),
		},
		After: map[string]any{
			"description": updated.Description,
			"total_debit": updated.TotalDebit.String(),
		},
	})

	return updated, nil
}
