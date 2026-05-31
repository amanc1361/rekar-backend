// Package reports — P&L by Dimension
//
// گزارش سود/زیان به‌تفکیک یک بُعد (پروژه یا مرکز هزینه).
// منطق:
//   1. همه ردیف‌های سند که در دوره مشخص هستند و dimension assignment دارند را می‌گیرد
//   2. به تفکیک (floating_sub, account) گروه می‌کند
//   3. برای هر sub: درآمد - هزینه = سود/زیان
//   4. خروجی: لیست subها با درآمد/هزینه/سود هر کدام

package reports

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/shopspring/decimal"
)

type DimensionalPnLUseCase struct {
	dimRepo  *repository.DimensionalPnLRepo
	subs     domain.FloatingSubRepository
	dimTypes domain.DimensionTypeRepository
}

func NewDimensionalPnLUseCase(
	dimRepo *repository.DimensionalPnLRepo,
	subs domain.FloatingSubRepository,
	dimTypes domain.DimensionTypeRepository,
) *DimensionalPnLUseCase {
	return &DimensionalPnLUseCase{dimRepo: dimRepo, subs: subs, dimTypes: dimTypes}
}

// DimensionPnLLine — یک سطر گزارش (یک پروژه یا مرکز هزینه)
type DimensionPnLLine struct {
	SubID        uuid.UUID       `json:"sub_id"`
	SubCode      string          `json:"sub_code"`
	SubName      string          `json:"sub_name"`
	TotalRevenue decimal.Decimal `json:"total_revenue"`
	TotalExpense decimal.Decimal `json:"total_expense"`
	NetIncome    decimal.Decimal `json:"net_income"`
	// breakdown بر حسب حساب
	RevenueLines []*AccountAmount `json:"revenue_lines"`
	ExpenseLines []*AccountAmount `json:"expense_lines"`
}

type AccountAmount struct {
	AccountID   uuid.UUID       `json:"account_id"`
	AccountCode string          `json:"account_code"`
	AccountName string          `json:"account_name"`
	Amount      decimal.Decimal `json:"amount"`
}

type DimensionPnLReport struct {
	DimensionTypeCode string              `json:"dimension_type_code"`
	DimensionTypeName string              `json:"dimension_type_name"`
	FromDate          time.Time           `json:"from_date"`
	ToDate            time.Time           `json:"to_date"`
	Lines             []*DimensionPnLLine `json:"lines"`
	GrandRevenue      decimal.Decimal     `json:"grand_revenue"`
	GrandExpense      decimal.Decimal     `json:"grand_expense"`
	GrandNetIncome    decimal.Decimal     `json:"grand_net_income"`
}

type DimensionPnLInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	DimensionTypeID uuid.UUID
	FromDate        time.Time
	ToDate          time.Time
}

func (uc *DimensionalPnLUseCase) Execute(
	ctx context.Context, in DimensionPnLInput,
) (*DimensionPnLReport, error) {
	dimType, err := uc.dimTypes.GetByID(ctx, in.TenantID, in.DimensionTypeID)
	if err != nil {
		return nil, err
	}

	// فقط revenue و expense
	accTypes := []domain.AccountType{
		domain.AccountTypeRevenue,
		domain.AccountTypeExpense,
		domain.AccountTypeContraRevenue,
	}

	sums, err := uc.dimRepo.SumByDimensionAndAccount(
		ctx, in.TenantID, in.FiscalYearID, in.DimensionTypeID,
		in.FromDate.Format("2006-01-02"), in.ToDate.Format("2006-01-02"),
		accTypes,
	)
	if err != nil {
		return nil, err
	}

	report := &DimensionPnLReport{
		DimensionTypeCode: dimType.Code,
		DimensionTypeName: dimType.Name,
		FromDate:          in.FromDate,
		ToDate:            in.ToDate,
		Lines:             []*DimensionPnLLine{},
	}

	// گروه‌بندی بر اساس sub
	subMap := map[uuid.UUID]*DimensionPnLLine{}
	for _, s := range sums {
		line, ok := subMap[s.FloatingSubID]
		if !ok {
			line = &DimensionPnLLine{
				SubID: s.FloatingSubID, SubCode: s.FloatingSubCode, SubName: s.FloatingSubName,
				RevenueLines: []*AccountAmount{},
				ExpenseLines: []*AccountAmount{},
			}
			subMap[s.FloatingSubID] = line
		}

		// محاسبه مبلغ بر اساس type
		var amount decimal.Decimal
		switch s.AccountType {
		case domain.AccountTypeRevenue:
			amount = s.TotalCredit.Sub(s.TotalDebit)
			line.TotalRevenue = line.TotalRevenue.Add(amount)
			line.RevenueLines = append(line.RevenueLines, &AccountAmount{
				AccountID: s.AccountID, AccountCode: s.AccountCode, AccountName: s.AccountName,
				Amount: amount,
			})
		case domain.AccountTypeExpense:
			amount = s.TotalDebit.Sub(s.TotalCredit)
			line.TotalExpense = line.TotalExpense.Add(amount)
			line.ExpenseLines = append(line.ExpenseLines, &AccountAmount{
				AccountID: s.AccountID, AccountCode: s.AccountCode, AccountName: s.AccountName,
				Amount: amount,
			})
		case domain.AccountTypeContraRevenue:
			amount = s.TotalDebit.Sub(s.TotalCredit)
			line.TotalRevenue = line.TotalRevenue.Sub(amount) // کاهش درآمد
		}
	}

	// محاسبه net income
	for _, line := range subMap {
		line.NetIncome = line.TotalRevenue.Sub(line.TotalExpense)
		report.Lines = append(report.Lines, line)
		report.GrandRevenue = report.GrandRevenue.Add(line.TotalRevenue)
		report.GrandExpense = report.GrandExpense.Add(line.TotalExpense)
	}
	report.GrandNetIncome = report.GrandRevenue.Sub(report.GrandExpense)

	// مرتب‌سازی بر اساس code
	sort.Slice(report.Lines, func(i, j int) bool {
		return report.Lines[i].SubCode < report.Lines[j].SubCode
	})

	return report, nil
}
