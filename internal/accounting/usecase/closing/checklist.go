// Package closing — Pre-close Checklist
//
// قبل از شروع فرایند بستن سال مالی، چندین موضوع باید بررسی شوند:
//
//   1. هیچ سند draft یا temp در آن سال وجود نداشته باشد
//   2. تراز آزمایشی متوازن باشد (جمع بدهکار = جمع بستانکار)
//   3. سال‌های قبلی همگی بسته شده باشند
//   4. حساب‌های سیستمی مورد نیاز (سود/زیان جاری/انباشته/اختتامیه/افتتاحیه) موجود باشند
//
// خروجی یک لیست از مواردی است که کاربر باید آنها را قبل از ادامه حل کند.

package closing

import (
	"context"
	"sort"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type ChecklistSeverity string

const (
	SeverityBlocker ChecklistSeverity = "blocker" // مانع از ادامه بستن می‌شود
	SeverityWarning ChecklistSeverity = "warning" // هشدار ولی مانع نیست
	SeverityInfo    ChecklistSeverity = "info"    // اطلاع‌رسانی
)

type ChecklistItem struct {
	Code        string            // identifier برای referencing از frontend
	Title       string            // عنوان قابل نمایش
	Description string            // توضیح
	Severity    ChecklistSeverity // blocker | warning | info
	Passed      bool              // آیا این مورد passed شده است
	ActionLabel string            // متن دکمه action (مثلا "مشاهده اسناد draft")
	ActionURL   string            // URL مرتبط (در frontend مدیریت می‌شود)
}

type ChecklistResult struct {
	Items     []*ChecklistItem
	CanStart  bool // اگر هیچ blocker passed=false نباشد، true
	HasIssues bool // اگر هیچ blocker یا warning passed=false نباشد، false
}

// RunChecklist اجرای کامل پیش‌نیازهای بستن
func (e *Engine) RunChecklist(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) (*ChecklistResult, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	result := &ChecklistResult{}

	// 1) آیا سند draft/temp وجود دارد؟
	result.Items = append(result.Items, e.checkNoPendingEntries(ctx, tenantID, fyID))

	// 2) آیا تراز آزمایشی متوازن است؟
	result.Items = append(result.Items, e.checkTrialBalance(ctx, tenantID, fyID, fy))

	// 3) آیا سال‌های قبلی همگی بسته‌اند؟
	result.Items = append(result.Items, e.checkPriorYearsClosed(ctx, tenantID, fy))

	// 4) حساب‌های سیستمی
	result.Items = append(result.Items, e.checkSystemAccounts(ctx, tenantID))

	// 5) Status فعلی سال مالی
	result.Items = append(result.Items, e.checkFiscalYearStatus(fy))

	// CanStart = هیچ blocker.passed=false نباشد
	canStart := true
	hasIssues := false
	for _, it := range result.Items {
		if !it.Passed {
			hasIssues = true
			if it.Severity == SeverityBlocker {
				canStart = false
			}
		}
	}
	result.CanStart = canStart
	result.HasIssues = hasIssues

	// Sort: blocker → warning → info, within each: failed first
	sort.SliceStable(result.Items, func(i, j int) bool {
		a, b := result.Items[i], result.Items[j]
		sev := severityOrder(a.Severity) - severityOrder(b.Severity)
		if sev != 0 {
			return sev < 0
		}
		// failed first
		if a.Passed != b.Passed {
			return !a.Passed
		}
		return false
	})

	return result, nil
}

func severityOrder(s ChecklistSeverity) int {
	switch s {
	case SeverityBlocker:
		return 0
	case SeverityWarning:
		return 1
	default:
		return 2
	}
}

// 1) Pending entries (draft/temp)
func (e *Engine) checkNoPendingEntries(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) *ChecklistItem {
	item := &ChecklistItem{
		Code:        "no_pending_entries",
		Title:       "همه اسناد حسابداری قطعی شده‌اند",
		Description: "نباید سند draft یا temp در این سال مالی وجود داشته باشد. این اسناد باید قطعی شوند یا حذف گردند.",
		Severity:    SeverityBlocker,
		ActionLabel: "مشاهده اسناد در انتظار",
		ActionURL:   "/accounting/journal?fy=" + fyID.String() + "&status=pending",
	}

	draftStatus := accdomain.StatusDraft
	tempStatus := accdomain.StatusTemp

	_, draftCount, err := e.journals.List(ctx, tenantID, accdomain.JournalFilter{
		FiscalYearID: &fyID, Status: &draftStatus,
	}, 1, 1)
	if err != nil {
		item.Passed = false
		item.Description = "خطا در بررسی اسناد draft: " + err.Error()
		return item
	}

	_, tempCount, err := e.journals.List(ctx, tenantID, accdomain.JournalFilter{
		FiscalYearID: &fyID, Status: &tempStatus,
	}, 1, 1)
	if err != nil {
		item.Passed = false
		item.Description = "خطا در بررسی اسناد temp: " + err.Error()
		return item
	}

	pending := draftCount + tempCount
	if pending == 0 {
		item.Passed = true
		item.Description = "هیچ سند draft یا temp در این سال مالی موجود نیست."
	} else {
		item.Passed = false
		item.Description = "تعداد " + intToStr(int(pending)) + " سند در وضعیت draft یا temp وجود دارد. این اسناد قبل از بستن سال باید قطعی شوند یا حذف گردند."
	}
	return item
}

// 2) Trial balance check — جمع بدهکار = جمع بستانکار
func (e *Engine) checkTrialBalance(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
	fy *accdomain.FiscalYear,
) *ChecklistItem {
	item := &ChecklistItem{
		Code:        "trial_balance_balanced",
		Title:       "تراز آزمایشی متوازن است",
		Description: "جمع کل بدهکار باید با جمع کل بستانکار برابر باشد.",
		Severity:    SeverityBlocker,
		ActionLabel: "مشاهده تراز آزمایشی",
		ActionURL:   "/accounting/reports/trial-balance?fy=" + fyID.String(),
	}

	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID: tenantID, FiscalYearID: fyID, ToDate: &endDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		item.Passed = false
		item.Description = "خطا در بررسی تراز: " + err.Error()
		return item
	}

	totalDebit := decimal.Zero
	totalCredit := decimal.Zero
	for _, r := range rows {
		totalDebit = totalDebit.Add(r.OpeningDebit.Add(r.PeriodDebit))
		totalCredit = totalCredit.Add(r.OpeningCredit.Add(r.PeriodCredit))
	}

	diff := totalDebit.Sub(totalCredit).Abs()
	if diff.IsZero() {
		item.Passed = true
		item.Description = "تراز کاملاً متوازن است: " + totalDebit.StringFixed(0) + " ریال"
	} else {
		item.Passed = false
		item.Description = "تراز نامتوازن است. اختلاف: " + diff.StringFixed(0) + " ریال (بدهکار: " + totalDebit.StringFixed(0) + " · بستانکار: " + totalCredit.StringFixed(0) + ")"
	}
	return item
}

// 3) Prior years closed
func (e *Engine) checkPriorYearsClosed(
	ctx context.Context,
	tenantID uuid.UUID,
	currentFY *accdomain.FiscalYear,
) *ChecklistItem {
	item := &ChecklistItem{
		Code:        "prior_years_closed",
		Title:       "همه سال‌های قبلی بسته شده‌اند",
		Description: "سال‌های مالی قبل از این سال باید همگی در وضعیت closed باشند.",
		Severity:    SeverityWarning,
		ActionLabel: "مشاهده سال‌های مالی",
		ActionURL:   "/accounting/fiscal-years",
	}

	allYears, err := e.fiscalYears.List(ctx, tenantID)
	if err != nil {
		item.Passed = false
		item.Description = "خطا در بررسی سال‌های مالی: " + err.Error()
		return item
	}

	var openPriors []string
	for _, y := range allYears {
		if y.ID == currentFY.ID {
			continue
		}
		// قبل از سال فعلی + در وضعیت open یا closing
		if y.StartDate.Before(currentFY.StartDate) {
			if y.Status == accdomain.FYOpen || y.Status == accdomain.FYClosing {
				openPriors = append(openPriors, y.Name)
			}
		}
	}

	if len(openPriors) == 0 {
		item.Passed = true
		item.Description = "همه سال‌های قبلی بسته شده‌اند."
	} else {
		item.Passed = false
		years := openPriors[0]
		for i := 1; i < len(openPriors); i++ {
			years += "، " + openPriors[i]
		}
		item.Description = "سال‌های مالی زیر هنوز بسته نشده‌اند: " + years
	}
	return item
}

// 4) System accounts exist
func (e *Engine) checkSystemAccounts(
	ctx context.Context,
	tenantID uuid.UUID,
) *ChecklistItem {
	item := &ChecklistItem{
		Code:        "system_accounts_exist",
		Title:       "حساب‌های سیستمی موجودند",
		Description: "حساب‌های سود/زیان جاری، سود انباشته، اختتامیه و افتتاحیه باید در دفتر حساب‌ها موجود باشند.",
		Severity:    SeverityInfo, // اگر نباشد، سیستم خودکار می‌سازد
	}

	codes := []struct{ code, name string }{
		{AccCodeCurrentProfitLoss, "سود/زیان جاری"},
		{AccCodeRetainedEarnings, "سود/زیان انباشته"},
		{AccCodeClosingBalance, "حساب اختتامیه"},
		{AccCodeOpeningBalance, "حساب افتتاحیه"},
	}

	var missing []string
	for _, c := range codes {
		acc, err := e.accounts.GetByCode(ctx, tenantID, c.code)
		if err != nil || acc == nil {
			missing = append(missing, c.name+" ("+c.code+")")
		}
	}

	if len(missing) == 0 {
		item.Passed = true
		item.Description = "همه حساب‌های سیستمی مورد نیاز موجودند."
	} else {
		item.Passed = false
		missingStr := missing[0]
		for i := 1; i < len(missing); i++ {
			missingStr += "، " + missing[i]
		}
		item.Description = "حساب‌های زیر موجود نیستند ولی سیستم در اولین مرحله بستن آنها را خودکار می‌سازد: " + missingStr
	}
	return item
}

// 5) Fiscal year status
func (e *Engine) checkFiscalYearStatus(fy *accdomain.FiscalYear) *ChecklistItem {
	item := &ChecklistItem{
		Code:     "fiscal_year_status",
		Title:    "وضعیت سال مالی مناسب است",
		Severity: SeverityBlocker,
	}

	switch fy.Status {
	case accdomain.FYOpen:
		item.Passed = true
		item.Description = "سال مالی در وضعیت باز است و آماده بستن می‌باشد."
	case accdomain.FYClosing:
		item.Passed = true
		item.Description = "سال مالی در حال بستن است. می‌توانید مراحل ناتمام را ادامه دهید."
	case accdomain.FYClosed:
		item.Passed = false
		item.Description = "این سال مالی قبلاً بسته شده است. برای ادامه باید آن را بازکنید."
	case accdomain.FYArchived:
		item.Passed = false
		item.Description = "این سال مالی بایگانی شده است و قابل تغییر نیست."
	default:
		item.Passed = false
		item.Description = "وضعیت سال مالی نامشخص است."
	}
	return item
}

// ── Helpers ──────────────────────────────────────────────────────

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// errorHelper — helper for converting to apperror
func newPreconditionErr(msg string) error {
	return apperror.New("CHECKLIST_FAILED", msg, 400)
}
