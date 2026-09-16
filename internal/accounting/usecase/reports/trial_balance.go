package reports

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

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

	// اگر سطح تجمیع تعیین شده باشد (کل/معین)، حساب‌های تفصیلی را تا آن سطح تجمیع می‌کنیم
	if filter.Level > 0 {
		rows, err = uc.aggregateToLevel(ctx, filter.TenantID, rows, filter.Level)
		if err != nil {
			return nil, err
		}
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
		// مانده‌های خالص
		report.TotalOpeningBalanceDebit = report.TotalOpeningBalanceDebit.Add(row.OpeningBalanceDebit)
		report.TotalOpeningBalanceCredit = report.TotalOpeningBalanceCredit.Add(row.OpeningBalanceCredit)
		report.TotalClosingBalanceDebit = report.TotalClosingBalanceDebit.Add(row.ClosingBalanceDebit)
		report.TotalClosingBalanceCredit = report.TotalClosingBalanceCredit.Add(row.ClosingBalanceCredit)
	}

	report.Rows = filtered
	// تراز است اگر هم گردش‌ها و هم مانده‌های خالص پایان دوره برابر باشند
	report.IsBalanced = report.TotalClosingDebit.Equal(report.TotalClosingCredit) &&
		report.TotalClosingBalanceDebit.Equal(report.TotalClosingBalanceCredit)
	return report, nil
}

// aggregateToLevel — مبالغ حساب‌های تفصیلی را تا سطح مشخص (کل=۱، معین=۲) تجمیع می‌کند.
// از مسیر سلسله‌مراتبی (path مثل 1/10/101/1011) برای یافتن جدّ هر حساب استفاده می‌شود.
func (uc *TrialBalanceUseCase) aggregateToLevel(
	ctx context.Context,
	tenantID uuid.UUID,
	rows []*domain.TrialBalanceRow,
	level int,
) ([]*domain.TrialBalanceRow, error) {
	// اطلاعات همه‌ی حساب‌ها (code → name/type) برای نام‌گذاری ردیف تجمیعی
	meta, err := uc.reports.AccountsMeta(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// path اجزای [g, kol, moin, tafsili] است که به level های [0,1,2,3] متناظرند.
	// برای تجمیع تا سطح N، prefix مسیر را تا index N می‌گیریم؛ کد جدّ = آخرین جزء prefix.
	groups := map[string]*domain.TrialBalanceRow{}

	for _, r := range rows {
		parts := strings.Split(r.AccountPath, "/")
		// اگر حساب از سطح موردنظر کم‌عمق‌تر است، خودش را نگه می‌داریم
		idx := level // جزء متناظر با سطح N در path (level 0 = index 0)
		if idx >= len(parts) {
			idx = len(parts) - 1
		}
		ancestorCode := parts[idx]
		row, ok := groups[ancestorCode]
		if !ok {
			name := ancestorCode
			atype := r.AccountType
			alevel := level
			if m, found := meta[ancestorCode]; found {
				name = m.Name
				atype = m.AccountType
				alevel = m.Level
			}
			row = &domain.TrialBalanceRow{
				AccountCode:  ancestorCode,
				AccountName:  name,
				AccountType:  atype,
				AccountLevel: alevel,
				AccountPath:  strings.Join(parts[:idx+1], "/"),
			}
			groups[ancestorCode] = row
		}
		row.OpeningDebit = row.OpeningDebit.Add(r.OpeningDebit)
		row.OpeningCredit = row.OpeningCredit.Add(r.OpeningCredit)
		row.PeriodDebit = row.PeriodDebit.Add(r.PeriodDebit)
		row.PeriodCredit = row.PeriodCredit.Add(r.PeriodCredit)
		row.ClosingDebit = row.ClosingDebit.Add(r.ClosingDebit)
		row.ClosingCredit = row.ClosingCredit.Add(r.ClosingCredit)
	}

	// مانده‌ی خالص هر سطح تجمیعی از گردش تجمیعی محاسبه می‌شود
	// (نه از جمع مانده‌های زیرمجموعه — چون مانده‌های بدهکار/بستانکار همدیگر را خنثی می‌کنند)
	out := make([]*domain.TrialBalanceRow, 0, len(groups))
	for _, row := range groups {
		row.ComputeBalances()
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].AccountCode < out[j].AccountCode
	})
	return out, nil
}
