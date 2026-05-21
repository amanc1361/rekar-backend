package journal

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ReverseEntryInput
type ReverseEntryInput struct {
	SourceEntryID uuid.UUID
	ReversalDate  time.Time
	Reason        string
}

// ReverseEntryUseCase ساخت سند معکوس برای اصلاح یک سند قطعی
//
// منطق:
//   - فقط برای سندهای final قابل اعمال
//   - ردیف‌های جدید: debit↔credit جابه‌جا می‌شوند
//   - source = 'reversal'، source_ref = id سند مبدأ
//   - سند معکوس همیشه draft ساخته می‌شود (کاربر می‌تواند بعد قطعی کند)
//   - description خودکار: "معکوس سند #X — {reason}"
type ReverseEntryUseCase struct {
	journals    domain.JournalRepository
	accounts    domain.AccountRepository
	dimTypes    domain.DimensionTypeRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewReverseEntryUseCase(
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *ReverseEntryUseCase {
	return &ReverseEntryUseCase{
		journals: journals, accounts: accounts, dimTypes: dimTypes,
		fiscalYears: fiscalYears, audit: audit,
	}
}

func (uc *ReverseEntryUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	in *ReverseEntryInput,
	userID uuid.UUID,
) (*domain.JournalEntry, error) {
	// مرحله ۱: گرفتن سند مبدأ
	source, err := uc.journals.GetByID(ctx, tenantID, in.SourceEntryID)
	if err != nil {
		return nil, err
	}

	// مرحله ۲: فقط final قابل reverse است
	if source.Status != domain.StatusFinal {
		return nil, apperror.New("CANNOT_REVERSE_NON_FINAL",
			"only final entries can be reversed (current status: "+string(source.Status)+")", 400)
	}

	// مرحله ۳: چک سال مالی reversal — معمولاً همان سال است یا سال جاری
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, source.FiscalYearID)
	if err != nil {
		return nil, err
	}

	// تاریخ معکوس باید در سال مالی باز باشد
	// اگر سال مالی مبدأ بسته شده، باید reversal به سال مالی فعلی برود
	targetFY := fy
	if !fy.IsOpen() {
		active, err := uc.fiscalYears.GetActive(ctx, tenantID)
		if err != nil || active == nil {
			return nil, apperror.New("NO_OPEN_FISCAL_YEAR",
				"source fiscal year is closed and no open year exists", 400)
		}
		targetFY = active
	}

	if in.ReversalDate.Before(targetFY.StartDate) || in.ReversalDate.After(targetFY.EndDate) {
		return nil, apperror.New("REVERSAL_DATE_OUT_OF_RANGE",
			"reversal date is outside target fiscal year range", 400)
	}

	// مرحله ۴: ساخت ردیف‌های معکوس (debit ↔ credit)
	lines := make([]domain.CreateLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		dims := make([]domain.LineDimensionInput, 0, len(l.Dimensions))
		for _, d := range l.Dimensions {
			dims = append(dims, domain.LineDimensionInput{
				DimensionTypeID: d.DimensionTypeID,
				FloatingSubID:   d.FloatingSubID,
			})
		}
		// debit و credit جابه‌جا می‌شوند
		lines = append(lines, domain.CreateLineInput{
			AccountID:    l.AccountID,
			Description:  "معکوس: " + l.Description,
			Debit:        l.Credit, // ⬅ swap
			Credit:       l.Debit,  // ⬅ swap
			CurrencyCode: l.CurrencyCode,
			FCAmount:     l.FCAmount,
			ExchangeRate: l.ExchangeRate,
			Dimensions:   dims,
		})
	}

	description := "معکوس سند شماره " + intToStr(source.DocumentNumber)
	if in.Reason != "" {
		description += " — " + in.Reason
	}

	createInput := &domain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    targetFY.ID,
		EntryDate:       in.ReversalDate,
		Description:     description,
		ReferenceNumber: "",
		Source:          domain.SourceReversal,
		SourceRef:       &source.ID,
		Lines:           lines,
	}

	// validate نه چندان لازم چون داریم از سند معتبر کپی می‌کنیم
	// ولی برای اطمینان دوباره بررسی می‌کنیم
	if err := validateLines(ctx, uc.accounts, uc.dimTypes, tenantID, lines); err != nil {
		return nil, apperror.New("REVERSAL_VALIDATION_FAILED",
			"reversal validation failed: "+err.Error(), 500)
	}

	// مرحله ۵: ساخت سند
	created, err := uc.journals.Create(ctx, createInput, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   created.ID,
		Action:     "reverse",
		UserID:     userID,
		Note:       in.Reason,
		After: map[string]any{
			"document_number": created.DocumentNumber,
			"source_id":       source.ID.String(),
		},
	})

	// silence import
	_ = decimal.Zero

	return created, nil
}
