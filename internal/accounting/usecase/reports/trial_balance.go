package reports

import (
	"context"

	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// TrialBalanceUseCase تراز آزمایشی
type TrialBalanceUseCase struct {
	reports domain.ReportRepository
}

func NewTrialBalanceUseCase(reports domain.ReportRepository) *TrialBalanceUseCase {
	return &TrialBalanceUseCase{reports: reports}
}

func (uc *TrialBalanceUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
) (*domain.TrialBalanceReport, error) {
	rows, err := uc.reports.AccountBalances(ctx, filter, nil)
	if err != nil {
		return nil, err
	}

	// فیلتر: فقط حساب‌هایی که حداقل یک حرکت دارند یا opening !=0
	filtered := []*domain.TrialBalanceRow{}
	report := &domain.TrialBalanceReport{}
	for _, row := range rows {
		if row.OpeningDebit.IsZero() && row.OpeningCredit.IsZero() &&
			row.PeriodDebit.IsZero() && row.PeriodCredit.IsZero() {
			continue
		}
		filtered = append(filtered, row)
		report.TotalOpeningDebit = report.TotalOpeningDebit.Add(row.OpeningDebit)
		report.TotalOpeningCredit = report.TotalOpeningCredit.Add(row.OpeningCredit)
		report.TotalPeriodDebit = report.TotalPeriodDebit.Add(row.PeriodDebit)
		report.TotalPeriodCredit = report.TotalPeriodCredit.Add(row.PeriodCredit)
		report.TotalClosingDebit = report.TotalClosingDebit.Add(row.ClosingDebit)
		report.TotalClosingCredit = report.TotalClosingCredit.Add(row.ClosingCredit)
	}

	report.Rows = filtered
	report.IsBalanced = report.TotalClosingDebit.Equal(report.TotalClosingCredit)
	return report, nil
}
