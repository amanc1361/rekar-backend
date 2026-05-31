// Package journal — Renumbering & Gap Detection
//
// دو قابلیت:
//   1. DetectGaps — تشخیص شکاف‌ها در شماره document_number
//   2. CompactNumbers — فشرده‌سازی شماره‌ها (فقط برای drafts)
//
// نکات مهم:
//   - فقط سندهای draft قابل renumber هستند
//   - سندهای temp/final/voided شماره‌شان ثابت می‌ماند (یکپارچگی audit)
//   - این عملیات atomic است (در یک transaction)
//   - سال مالی نباید بسته باشد

package journal

import (
	"context"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── Gap Detection ─────────────────────────────────────────────────

type NumberGap struct {
	StartAfter int    `json:"start_after"` // شماره موجود قبل از شکاف
	EndBefore  int    `json:"end_before"`  // شماره موجود بعد از شکاف
	Missing    []int  `json:"missing"`     // شماره‌های گم‌شده
	Count      int    `json:"count"`       // تعداد گم‌شده‌ها
	Label      string `json:"label"`       // مثل: "۵ - ۸ (۲ شماره گم: ۶، ۷)"
}

type GapReport struct {
	TenantID         uuid.UUID    `json:"tenant_id"`
	FiscalYearID     uuid.UUID    `json:"fiscal_year_id"`
	TotalEntries     int          `json:"total_entries"`
	HighestNumber    int          `json:"highest_number"`
	ExpectedHighest  int          `json:"expected_highest"` // اگر گپ نبود
	TotalGaps        int          `json:"total_gaps"`
	TotalMissingNums int          `json:"total_missing_numbers"`
	Gaps             []*NumberGap `json:"gaps"`
}

type DetectGapsUseCase struct {
	journals domain.JournalRepository
}

func NewDetectGapsUseCase(j domain.JournalRepository) *DetectGapsUseCase {
	return &DetectGapsUseCase{journals: j}
}

func (uc *DetectGapsUseCase) Execute(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) (*GapReport, error) {
	numbers, err := uc.journals.ListDocumentNumbers(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	report := &GapReport{
		TenantID:     tenantID,
		FiscalYearID: fyID,
		TotalEntries: len(numbers),
		Gaps:         []*NumberGap{},
	}

	if len(numbers) == 0 {
		return report, nil
	}

	sort.Ints(numbers)
	report.HighestNumber = numbers[len(numbers)-1]
	report.ExpectedHighest = len(numbers)

	// detect gaps — همه‌جا که اختلاف بیش از ۱ است
	for i := 1; i < len(numbers); i++ {
		prev := numbers[i-1]
		cur := numbers[i]
		if cur-prev > 1 {
			missing := []int{}
			for m := prev + 1; m < cur; m++ {
				missing = append(missing, m)
			}
			gap := &NumberGap{
				StartAfter: prev,
				EndBefore:  cur,
				Missing:    missing,
				Count:      len(missing),
				Label:      formatGapLabel(prev, cur, missing),
			}
			report.Gaps = append(report.Gaps, gap)
			report.TotalMissingNums += len(missing)
		}
	}
	report.TotalGaps = len(report.Gaps)

	// چک: اگر اولین شماره ۱ نیست
	if numbers[0] > 1 {
		missing := []int{}
		for m := 1; m < numbers[0]; m++ {
			missing = append(missing, m)
		}
		startGap := &NumberGap{
			StartAfter: 0,
			EndBefore:  numbers[0],
			Missing:    missing,
			Count:      len(missing),
			Label:      formatGapLabel(0, numbers[0], missing),
		}
		report.Gaps = append([]*NumberGap{startGap}, report.Gaps...)
		report.TotalGaps++
		report.TotalMissingNums += len(missing)
	}

	return report, nil
}

func formatGapLabel(start, end int, missing []int) string {
	if len(missing) == 1 {
		return "شماره " + itoa(missing[0]) + " گم شده"
	}
	if len(missing) == 2 {
		return "شماره‌های " + itoa(missing[0]) + " و " + itoa(missing[1]) + " گم شده‌اند"
	}
	return "بین " + itoa(start) + " و " + itoa(end) + " — " + itoa(len(missing)) + " شماره گم شده"
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

// ── Compact Numbering ─────────────────────────────────────────────

// CompactNumbersUseCase فشرده‌سازی شماره‌گذاری — فقط برای drafts
//
// منطق:
//   1. لیست همه شماره‌های موجود را می‌گیرد
//   2. اگر گپ ندارد، نیازی به کار نیست
//   3. ابتدا یک trial: شناسایی آن سندهایی که می‌توان renumber کرد (فقط drafts)
//   4. سپس در transaction:
//      - برای هر draft، شماره جدید (بدون گپ) را تخصیص می‌دهد
//      - شماره‌های temp/final ثابت می‌مانند
//      - sequence را به مقدار جدید تنظیم می‌کند
//
// نتیجه: گپ‌ها فقط در محل drafts برداشته می‌شوند. اگر بین temp/finalها گپ
// باشد، نمی‌توان آن را برداشت (چون شماره‌شان قفل است).
type CompactNumbersUseCase struct {
	journals    domain.JournalRepository
	fiscalYears domain.FiscalYearRepository
	txMgr       domain.TxManager
	audit       domain.AuditLogRepository
}

func NewCompactNumbersUseCase(
	j domain.JournalRepository,
	f domain.FiscalYearRepository,
	tx domain.TxManager,
	a domain.AuditLogRepository,
) *CompactNumbersUseCase {
	return &CompactNumbersUseCase{journals: j, fiscalYears: f, txMgr: tx, audit: a}
}

type CompactResult struct {
	Renumbered     int          `json:"renumbered"`      // تعداد سندهای renumber‌شده
	SkippedLocked  int          `json:"skipped_locked"`  // تعداد skip به دلیل final/temp
	GapsRemoved    int          `json:"gaps_removed"`    // تعداد گپ‌های برطرف‌شده
	NewSeqValue    int          `json:"new_seq_value"`   // مقدار جدید sequence
	Changes        []RenumberOp `json:"changes"`         // لیست تغییرات
}

type RenumberOp struct {
	EntryID    uuid.UUID `json:"entry_id"`
	OldNumber  int       `json:"old_number"`
	NewNumber  int       `json:"new_number"`
	EntryDate  string    `json:"entry_date,omitempty"`
}

func (uc *CompactNumbersUseCase) Execute(
	ctx context.Context,
	tenantID, fyID, userID uuid.UUID,
) (*CompactResult, error) {
	// 1) چک سال مالی
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"فشرده‌سازی شماره‌گذاری در سال مالی بسته مجاز نیست", 400)
	}

	// 2) دریافت همه سندها (با paging بزرگ)
	allEntries, _, err := uc.journals.List(ctx, tenantID, domain.JournalFilter{
		FiscalYearID: &fyID,
	}, 1, 100000)
	if err != nil {
		return nil, err
	}

	// 3) مرتب‌سازی بر اساس entry_date, document_number
	sort.SliceStable(allEntries, func(i, j int) bool {
		if allEntries[i].EntryDate.Equal(allEntries[j].EntryDate) {
			return allEntries[i].DocumentNumber < allEntries[j].DocumentNumber
		}
		return allEntries[i].EntryDate.Before(allEntries[j].EntryDate)
	})

	// 4) محاسبه شماره‌های جدید
	result := &CompactResult{Changes: []RenumberOp{}}
	expectedNum := 1
	for _, e := range allEntries {
		// سندهای غیر draft شماره‌شان ثابت می‌ماند
		if e.Status != domain.StatusDraft {
			result.SkippedLocked++
			// expected‌ را به جلو ببر تا با شماره فعلی این سند هماهنگ باشد
			if e.DocumentNumber >= expectedNum {
				expectedNum = e.DocumentNumber + 1
			}
			continue
		}
		// draft: اگر شماره‌اش متفاوت از expected است، renumber کن
		if e.DocumentNumber != expectedNum {
			result.Changes = append(result.Changes, RenumberOp{
				EntryID:   e.ID,
				OldNumber: e.DocumentNumber,
				NewNumber: expectedNum,
				EntryDate: e.EntryDate.Format("2006-01-02"),
			})
			result.Renumbered++
		}
		expectedNum++
	}

	if result.Renumbered == 0 {
		return result, nil
	}

	// 5) شمارش گپ‌های برطرف‌شده — قبل از تغییر، گپ‌ها را شمارش کن
	gapRep := &DetectGapsUseCase{journals: uc.journals}
	gapsBefore, _ := gapRep.Execute(ctx, tenantID, fyID)

	// 6) اعمال تغییرات در یک transaction
	// نکته: ابتدا همه را به شماره‌های منفی (موقت) منتقل می‌کنیم
	// تا تداخل unique-constraint نداشته باشیم، سپس به شماره‌های نهایی
	tx, err := uc.txMgr.BeginTx(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// مرحله ۱: همه renumberable را موقتاً به منفی ببر
	for i, op := range result.Changes {
		tempNum := -1000000 - i // اطمینان از عدم تداخل
		if err := uc.journals.RenumberDocument(ctx, tx, tenantID, op.EntryID, tempNum); err != nil {
			return nil, err
		}
	}
	// مرحله ۲: شماره‌های نهایی
	for _, op := range result.Changes {
		if err := uc.journals.RenumberDocument(ctx, tx, tenantID, op.EntryID, op.NewNumber); err != nil {
			return nil, err
		}
	}

	// 7) reset sequence
	result.NewSeqValue = expectedNum
	if err := uc.journals.ResetSequence(ctx, tx, tenantID, fyID, domain.SequenceDocument, expectedNum); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// 8) audit
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "fiscal_year",
		EntityID:   fyID,
		Action:     "compact_numbering",
		UserID:     userID,
		Note:       "فشرده‌سازی شماره‌گذاری — " + itoa(result.Renumbered) + " سند renumber شد",
	})

	gapsAfter, _ := gapRep.Execute(ctx, tenantID, fyID)
	if gapsBefore != nil && gapsAfter != nil {
		result.GapsRemoved = gapsBefore.TotalGaps - gapsAfter.TotalGaps
	}

	return result, nil
}
