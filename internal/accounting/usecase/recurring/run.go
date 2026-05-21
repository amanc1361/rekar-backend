package recurring

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	templates_uc "github.com/saas-accounting/backend/internal/accounting/usecase/templates"
)

// RunDueUseCase اجرای اسناد دوره‌ای که next_run_date <= today
//
// این عمل می‌تواند:
//   - دستی توسط کاربر در UI
//   - خودکار توسط cron در ساعت ۲ بامداد
type RunDueUseCase struct {
	recurring   domain.RecurringRepository
	expand      *templates_uc.ExpandUseCase
	fiscalYears domain.FiscalYearRepository
}

func NewRunDueUseCase(
	recurring domain.RecurringRepository,
	expand *templates_uc.ExpandUseCase,
	fiscalYears domain.FiscalYearRepository,
) *RunDueUseCase {
	return &RunDueUseCase{recurring: recurring, expand: expand, fiscalYears: fiscalYears}
}

// RunResult نتیجه اجرا
type RunResult struct {
	RecurringID  uuid.UUID
	Name         string
	JournalID    *uuid.UUID
	Success      bool
	Error        string
}

// Execute برای یک tenant همه‌ی recurring های due را اجرا می‌کند
func (uc *RunDueUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	asOf time.Time,
	userID uuid.UUID,
) ([]*RunResult, error) {
	dueList, err := uc.recurring.GetDueRecurrings(ctx, tenantID, asOf)
	if err != nil {
		return nil, err
	}

	// سال مالی فعال — برای ساخت اسناد
	activeFY, err := uc.fiscalYears.GetActive(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	results := make([]*RunResult, 0, len(dueList))
	for _, rec := range dueList {
		result := &RunResult{RecurringID: rec.ID, Name: rec.Name}

		if activeFY == nil {
			result.Error = "no active fiscal year"
			results = append(results, result)
			continue
		}

		// تاریخ سند: همان next_run_date
		entryDate := asOf
		if rec.NextRunDate != nil {
			entryDate = *rec.NextRunDate
		}

		// expand template
		entry, err := uc.expand.Execute(ctx, tenantID, &domain.ExpandTemplateInput{
			TemplateID:     rec.TemplateID,
			FiscalYearID:   activeFY.ID,
			EntryDate:      entryDate,
			Description:    rec.Name + " (سند دوره‌ای — " + entryDate.Format("2006-01-02") + ")",
			VariableValues: rec.VariableValues,
		}, userID)

		if err != nil {
			result.Error = err.Error()
			results = append(results, result)
			continue
		}

		result.JournalID = &entry.ID
		result.Success = true

		// به‌روزرسانی last_run + next_run
		nextRun := rec.CalculateNextRun(asOf)
		_ = uc.recurring.UpdateRunStatus(ctx, tenantID, rec.ID, &asOf, nextRun)

		results = append(results, result)
	}

	return results, nil
}
