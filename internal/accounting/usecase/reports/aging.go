package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// AgingUseCase — سن مطالبات (receivable) / سن بدهی‌ها (payable) روی سرفصل حسابداری.
//
// الگوریتم (استاندارد بدون تخصیص صریح پرداخت):
//   برای هر تفصیلی، مانده‌ی باز = Σافزاینده − Σکاهنده (بدهکار−بستانکار برای مطالبات، برعکس برای بدهی).
//   اگر مانده ≤ ۰ → بسته است، حذف. وگرنه مانده را از «جدیدترین» ردیف‌های افزاینده به عقب پر می‌کنیم
//   (پرداخت‌ها قدیمی‌ترین‌ها را تسویه کرده‌اند — FIFO). سن هر تکه = as_of − تاریخ سند.
type AgingUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
	dimTypes domain.DimensionTypeRepository
}

func NewAgingUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
) *AgingUseCase {
	return &AgingUseCase{reports: reports, accounts: accounts, dimTypes: dimTypes}
}

var defaultBuckets = []domain.AgingBucket{
	{Label: "جاری (۰ تا ۳۰ روز)", MinDay: 0, MaxDay: 30},
	{Label: "۳۱ تا ۶۰ روز", MinDay: 31, MaxDay: 60},
	{Label: "۶۱ تا ۹۰ روز", MinDay: 61, MaxDay: 90},
	{Label: "۹۱ تا ۱۸۰ روز", MinDay: 91, MaxDay: 180},
	{Label: "بیش از ۱۸۰ روز", MinDay: 181, MaxDay: -1},
}

func bucketIndex(days int) int {
	for i, b := range defaultBuckets {
		if days >= b.MinDay && (b.MaxDay < 0 || days <= b.MaxDay) {
			return i
		}
	}
	return len(defaultBuckets) - 1
}

func (uc *AgingUseCase) Execute(
	ctx context.Context,
	tenantID, fiscalYearID, accountID, dimensionTypeID uuid.UUID,
	asOf time.Time,
	direction string, // "receivable" | "payable"
	includeNonFinal bool,
) (*domain.AgingReport, error) {
	if direction != "payable" {
		direction = "receivable"
	}
	acc, err := uc.accounts.GetByID(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}
	dt, err := uc.dimTypes.GetByID(ctx, tenantID, dimensionTypeID)
	if err != nil {
		return nil, err
	}
	items, err := uc.reports.AgingItems(ctx, tenantID, fiscalYearID, accountID, dimensionTypeID, asOf, includeNonFinal)
	if err != nil {
		return nil, err
	}

	labels := make([]string, len(defaultBuckets))
	for i, b := range defaultBuckets {
		labels[i] = b.Label
	}
	report := &domain.AgingReport{
		AsOfDate: asOf, Direction: direction,
		AccountID: accountID, AccountCode: acc.Code, AccountName: acc.Name,
		DimensionType: dt.Name, BucketLabels: labels,
		BucketTotals: make([]decimal.Decimal, len(defaultBuckets)),
	}

	// گروه‌بندی به تفکیک تفصیلی (ورودی از repo مرتب است)
	type group struct {
		id         uuid.UUID
		code, name string
		items      []*domain.AgingOpenItem
	}
	var groups []*group
	var cur *group
	for _, it := range items {
		if cur == nil || cur.id != it.FloatingSubID {
			cur = &group{id: it.FloatingSubID, code: it.FloatingSubCode, name: it.FloatingSubName}
			groups = append(groups, cur)
		}
		cur.items = append(cur.items, it)
	}

	for _, g := range groups {
		// افزاینده/کاهنده بر اساس جهت
		inc := func(it *domain.AgingOpenItem) decimal.Decimal {
			if direction == "receivable" {
				return it.Debit
			}
			return it.Credit
		}
		dec := func(it *domain.AgingOpenItem) decimal.Decimal {
			if direction == "receivable" {
				return it.Credit
			}
			return it.Debit
		}
		balance := decimal.Zero
		for _, it := range g.items {
			balance = balance.Add(inc(it)).Sub(dec(it))
		}
		if !balance.IsPositive() {
			continue // تسویه‌شده یا مانده‌ی معکوس
		}

		row := &domain.AgingRow{
			FloatingSubID: g.id, FloatingSubCode: g.code, FloatingSubName: g.name,
			Balance: balance, Buckets: make([]decimal.Decimal, len(defaultBuckets)),
		}
		// توزیع مانده روی جدیدترین اقلام افزاینده (FIFO: قدیمی‌ها تسویه شده‌اند)
		remaining := balance
		for k := len(g.items) - 1; k >= 0 && remaining.IsPositive(); k-- {
			amt := inc(g.items[k])
			if !amt.IsPositive() {
				continue
			}
			take := amt
			if take.GreaterThan(remaining) {
				take = remaining
			}
			days := int(asOf.Sub(g.items[k].EntryDate).Hours() / 24)
			if days < 0 {
				days = 0
			}
			bi := bucketIndex(days)
			row.Buckets[bi] = row.Buckets[bi].Add(take)
			if days > row.OldestDays {
				row.OldestDays = days
			}
			remaining = remaining.Sub(take)
		}
		// اگر به هر دلیل باقی ماند (مثلاً مانده‌ی اول دوره بدون ردیف افزاینده)، در قدیمی‌ترین بازه
		if remaining.IsPositive() {
			last := len(defaultBuckets) - 1
			row.Buckets[last] = row.Buckets[last].Add(remaining)
		}

		report.Rows = append(report.Rows, row)
		report.Total = report.Total.Add(balance)
		for i := range row.Buckets {
			report.BucketTotals[i] = report.BucketTotals[i].Add(row.Buckets[i])
		}
	}
	return report, nil
}
