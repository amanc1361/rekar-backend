package journal

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CopyEntryInput
type CopyEntryInput struct {
	SourceEntryID      uuid.UUID
	TargetFiscalYearID uuid.UUID // معمولاً همان سال جاری
	NewEntryDate       time.Time
	NewDescription     string // اگر خالی، از اصلی کپی می‌شود
	CopyReference      bool   // آیا شماره عطف هم کپی شود
}

// CopyEntryUseCase کپی یک سند موجود به سند جدید (draft)
//
// قواعد:
//  1. سند مبدأ می‌تواند هر وضعیتی داشته باشد (draft/temp/final)
//  2. سند مقصد همیشه draft ساخته می‌شود
//  3. ردیف‌ها (با dimensions) عیناً کپی می‌شوند
//  4. shomareh sanad جدید allocate می‌شود
//  5. source = 'copy'، source_ref = id سند مبدأ
//  6. تاریخ سند مقصد می‌تواند متفاوت باشد
//  7. می‌توان از سال‌های مالی قبلی هم کپی کرد (target_fiscal_year می‌تواند متفاوت باشد)
type CopyEntryUseCase struct {
	journals    domain.JournalRepository
	accounts    domain.AccountRepository
	dimTypes    domain.DimensionTypeRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewCopyEntryUseCase(
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *CopyEntryUseCase {
	return &CopyEntryUseCase{
		journals: journals, accounts: accounts, dimTypes: dimTypes,
		fiscalYears: fiscalYears, audit: audit,
	}
}

func (uc *CopyEntryUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	in *CopyEntryInput,
	userID uuid.UUID,
) (*domain.JournalEntry, error) {
	// مرحله ۱: گرفتن سند مبدأ
	source, err := uc.journals.GetByID(ctx, tenantID, in.SourceEntryID)
	if err != nil {
		return nil, err
	}
	if source.Status == domain.StatusVoided {
		return nil, apperror.New("CANNOT_COPY_VOIDED",
			"cannot copy a voided entry", 400)
	}

	// مرحله ۲: چک سال مالی مقصد
	targetFY, err := uc.fiscalYears.GetByID(ctx, tenantID, in.TargetFiscalYearID)
	if err != nil {
		return nil, apperror.New("FISCAL_YEAR_NOT_FOUND",
			"target fiscal year not found", 400)
	}
	if !targetFY.IsOpen() {
		return nil, apperror.New("FISCAL_YEAR_CLOSED",
			"target fiscal year is closed", 400)
	}
	if in.NewEntryDate.Before(targetFY.StartDate) || in.NewEntryDate.After(targetFY.EndDate) {
		return nil, apperror.New("ENTRY_DATE_OUT_OF_RANGE",
			"entry date is outside target fiscal year range", 400)
	}

	// مرحله ۳: ساخت input برای سند جدید
	description := in.NewDescription
	if description == "" {
		description = source.Description + " (کپی)"
	}
	refNumber := ""
	if in.CopyReference {
		refNumber = source.ReferenceNumber
	}

	lines := make([]domain.CreateLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		dims := make([]domain.LineDimensionInput, 0, len(l.Dimensions))
		for _, d := range l.Dimensions {
			dims = append(dims, domain.LineDimensionInput{
				DimensionTypeID: d.DimensionTypeID,
				FloatingSubID:   d.FloatingSubID,
			})
		}
		lines = append(lines, domain.CreateLineInput{
			AccountID:    l.AccountID,
			Description:  l.Description,
			Debit:        l.Debit,
			Credit:       l.Credit,
			CurrencyCode: l.CurrencyCode,
			FCAmount:     l.FCAmount,
			ExchangeRate: l.ExchangeRate,
			Dimensions:   dims,
		})
	}

	createInput := &domain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    in.TargetFiscalYearID,
		EntryDate:       in.NewEntryDate,
		Description:     description,
		ReferenceNumber: refNumber,
		Source:          domain.SourceCopy,
		SourceRef:       &source.ID,
		Lines:           lines,
	}

	// مرحله ۴: validate (همان قواعد سند معمولی)
	if err := validateLines(ctx, uc.accounts, uc.dimTypes, tenantID, lines); err != nil {
		return nil, err
	}

	// مرحله ۵: ساخت
	created, err := uc.journals.Create(ctx, createInput, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   created.ID,
		Action:     "copy",
		UserID:     userID,
		Note:       "Copied from entry " + source.ID.String(),
		After: map[string]any{
			"document_number": created.DocumentNumber,
			"source_id":       source.ID.String(),
		},
	})

	return created, nil
}
