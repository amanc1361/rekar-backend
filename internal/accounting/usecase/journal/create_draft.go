package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CreateDraftUseCase ساخت سند جدید (همیشه draft)
// شماره سند (document_number) به صورت atomic allocate می‌شود
type CreateDraftUseCase struct {
	journals    domain.JournalRepository
	accounts    domain.AccountRepository
	dimTypes    domain.DimensionTypeRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewCreateDraftUseCase(
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *CreateDraftUseCase {
	return &CreateDraftUseCase{
		journals: journals, accounts: accounts, dimTypes: dimTypes,
		fiscalYears: fiscalYears, audit: audit,
	}
}

func (uc *CreateDraftUseCase) Execute(
	ctx context.Context,
	in *domain.CreateJournalInput,
	userID uuid.UUID,
) (*domain.JournalEntry, error) {
	// چک وجود سال مالی و باز بودن آن
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, apperror.New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", 400)
	}
	// سیستم‌سندها (closing/opening) می‌توانند در حالت closing هم ثبت شوند
	isSystemSource := in.Source == domain.SourceClosing || in.Source == domain.SourceOpening
	if !fy.IsOpen() {
		if !isSystemSource {
			return nil, apperror.New("FISCAL_YEAR_CLOSED",
				"سال مالی بسته است — امکان ثبت سند جدید نیست", 400)
		}
		// اگر حتی برای سیستم‌سند هم سال closed باشد، مجاز نیست
		if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
			return nil, apperror.New("FISCAL_YEAR_CLOSED",
				"سال مالی بسته است — حتی اسناد سیستمی هم قابل ثبت نیستند", 400)
		}
	}

	// چک تاریخ در محدوده‌ی سال مالی
	if in.EntryDate.Before(fy.StartDate) || in.EntryDate.After(fy.EndDate) {
		return nil, apperror.New("ENTRY_DATE_OUT_OF_RANGE",
			"تاریخ سند خارج از بازه‌ی سال مالی است", 400)
	}

	// validate ردیف‌ها — سندهای بستن/افتتاحیه از قاعده‌ی بُعد اجباری معاف‌اند
	skipDims := in.Source == domain.SourceClosing || in.Source == domain.SourceOpening
	if err := validateLines(ctx, uc.accounts, uc.dimTypes, in.TenantID, in.Lines, skipDims); err != nil {
		return nil, err
	}

	if in.Source == "" {
		in.Source = domain.SourceManual
	}

	// repository خودش document_number را allocate می‌کند (atomic)
	created, err := uc.journals.Create(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "journal_entry",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After: map[string]any{
			"document_number": created.DocumentNumber,
			"date":            created.EntryDate.Format("2006-01-02"),
			"total_debit":     created.TotalDebit.String(),
		},
	})

	return created, nil
}
