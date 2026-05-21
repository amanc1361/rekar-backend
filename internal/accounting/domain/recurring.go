package domain

import (
	"time"

	"github.com/google/uuid"
)

// RecurringFrequency دوره‌بندی
type RecurringFrequency string

const (
	FreqDaily   RecurringFrequency = "daily"
	FreqWeekly  RecurringFrequency = "weekly"
	FreqMonthly RecurringFrequency = "monthly"
	FreqYearly  RecurringFrequency = "yearly"
)

// RecurringEntry سند دوره‌ای — قالب در روزهای مشخص خودکار اجرا می‌شود
type RecurringEntry struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	TemplateID     uuid.UUID
	Name           string
	Frequency      RecurringFrequency
	DayOfMonth     *int  // برای monthly
	DayOfWeek      *int  // برای weekly (0=شنبه ... 6=جمعه)
	StartDate      time.Time
	EndDate        *time.Time
	LastRunDate    *time.Time
	NextRunDate    *time.Time
	IsActive       bool
	VariableValues map[string]string
	CreatedAt      time.Time
	CreatedBy      uuid.UUID
}

// CreateRecurringInput
type CreateRecurringInput struct {
	TenantID       uuid.UUID
	TemplateID     uuid.UUID
	Name           string
	Frequency      RecurringFrequency
	DayOfMonth     *int
	DayOfWeek      *int
	StartDate      time.Time
	EndDate        *time.Time
	VariableValues map[string]string
}

// CalculateNextRun محاسبه تاریخ اجرای بعدی
func (r *RecurringEntry) CalculateNextRun(from time.Time) *time.Time {
	if !r.IsActive {
		return nil
	}
	if r.EndDate != nil && from.After(*r.EndDate) {
		return nil
	}

	var next time.Time
	switch r.Frequency {
	case FreqDaily:
		next = from.AddDate(0, 0, 1)
	case FreqWeekly:
		next = from.AddDate(0, 0, 7)
	case FreqMonthly:
		next = from.AddDate(0, 1, 0)
		// تنظیم day_of_month
		if r.DayOfMonth != nil {
			year, month, _ := next.Date()
			lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, next.Location()).Day()
			day := *r.DayOfMonth
			if day > lastDay {
				day = lastDay
			}
			next = time.Date(year, month, day, 0, 0, 0, 0, next.Location())
		}
	case FreqYearly:
		next = from.AddDate(1, 0, 0)
	default:
		return nil
	}

	if r.EndDate != nil && next.After(*r.EndDate) {
		return nil
	}
	return &next
}
