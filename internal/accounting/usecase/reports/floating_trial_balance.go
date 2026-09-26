package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// FloatingTrialBalanceUseCase — تراز تفصیلی شناور
// تراز به تفکیک مشتری/پروژه/مرکز هزینه (یک نوع بُعد)، اختیاراً محدود به یک معین.
type FloatingTrialBalanceUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
	tafsilis domain.TafsiliRepository
}

func NewFloatingTrialBalanceUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
	tafsilis domain.TafsiliRepository,
) *FloatingTrialBalanceUseCase {
	return &FloatingTrialBalanceUseCase{reports: reports, accounts: accounts, tafsilis: tafsilis}
}

func (uc *FloatingTrialBalanceUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
	tafsiliType *int16,
	accountID *uuid.UUID,
) (*domain.FloatingTrialBalanceReport, error) {
	dtName, err := tafsiliTypeName(ctx, uc.tafsilis, tafsiliType)
	if err != nil {
		return nil, err
	}
	report := &domain.FloatingTrialBalanceReport{
		TafsiliType:     tafsiliType,
		TafsiliTypeName: dtName,
		AccountID:       accountID,
	}
	if accountID != nil {
		acc, err := uc.accounts.GetByID(ctx, filter.TenantID, *accountID)
		if err != nil {
			return nil, err
		}
		report.AccountCode = acc.Code
		report.AccountName = acc.Name
	}

	rows, err := uc.reports.FloatingTrialBalance(ctx, filter, tafsiliType, accountID)
	if err != nil {
		return nil, err
	}

	// فقط تفصیلی‌هایی که گردش یا مانده دارند
	filtered := make([]*domain.FloatingTrialBalanceRow, 0, len(rows))
	for _, r := range rows {
		if r.OpeningDebit.IsZero() && r.OpeningCredit.IsZero() && r.PeriodDebit.IsZero() && r.PeriodCredit.IsZero() {
			continue
		}
		filtered = append(filtered, r)
		report.TotalPeriodDebit = report.TotalPeriodDebit.Add(r.PeriodDebit)
		report.TotalPeriodCredit = report.TotalPeriodCredit.Add(r.PeriodCredit)
		report.TotalOpeningBalanceDebit = report.TotalOpeningBalanceDebit.Add(r.OpeningBalanceDebit)
		report.TotalOpeningBalanceCredit = report.TotalOpeningBalanceCredit.Add(r.OpeningBalanceCredit)
		report.TotalClosingBalanceDebit = report.TotalClosingBalanceDebit.Add(r.ClosingBalanceDebit)
		report.TotalClosingBalanceCredit = report.TotalClosingBalanceCredit.Add(r.ClosingBalanceCredit)
	}
	report.Rows = filtered
	return report, nil
}
