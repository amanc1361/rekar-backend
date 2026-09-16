package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// BalanceSheetUseCase ترازنامه به تاریخ مشخص
//
// منطق:
//  1. مانده همه‌ی حساب‌های Asset/Liability/Equity/ContraAsset از ابتدای سال تا as_of_date
//  2. ساخت درخت بر اساس parent_id
//  3. محاسبه سود/زیان دوره برای صحت موازنه
type BalanceSheetUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
	fy       domain.FiscalYearRepository
}

func NewBalanceSheetUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
	fy domain.FiscalYearRepository,
) *BalanceSheetUseCase {
	return &BalanceSheetUseCase{reports: reports, accounts: accounts, fy: fy}
}

func (uc *BalanceSheetUseCase) Execute(
	ctx context.Context,
	tenantID, fiscalYearID uuid.UUID,
	asOfDate time.Time,
	includeNonFinal bool,
) (*domain.BalanceSheetReport, error) {
	fy, err := uc.fy.GetByID(ctx, tenantID, fiscalYearID)
	if err != nil {
		return nil, err
	}

	// از ابتدای سال تا as_of_date — همه ردیف‌ها
	filter := domain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fiscalYearID,
		FromDate:        &fy.StartDate,
		ToDate:          &asOfDate,
		IncludeNonFinal: includeNonFinal,
	}

	balances, err := uc.reports.AccountBalances(ctx, filter, nil)
	if err != nil {
		return nil, err
	}

	// نقشه‌ی account_id → balance (به ارز پایه)
	// مانده = closing_debit - closing_credit
	// برای asset/expense: مثبت یعنی بدهکار (طبیعی)
	// برای liability/equity/revenue: مانده طبیعی credit پس closing_credit - closing_debit
	// ولی برای نمایش، مانده‌ی نهایی به ارز پایه مهم است
	balanceMap := make(map[uuid.UUID]decimal.Decimal, len(balances))
	for _, b := range balances {
		// signed balance:
		// asset, expense, contra_revenue → debit nature (closing_debit - closing_credit)
		// liability, equity, revenue, contra_asset → credit nature (closing_credit - closing_debit)
		switch b.AccountType {
		case domain.AccountTypeAsset, domain.AccountTypeExpense, domain.AccountTypeContraRevenue:
			balanceMap[b.AccountID] = b.ClosingDebit.Sub(b.ClosingCredit)
		default:
			balanceMap[b.AccountID] = b.ClosingCredit.Sub(b.ClosingDebit)
		}
	}

	// همه حساب‌ها برای ساخت درخت
	allAccounts, err := uc.accounts.GetTree(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// محاسبه net income از revenue/expense
	netIncome := decimal.Zero
	for _, acc := range allAccounts {
		if acc.AccountType == domain.AccountTypeRevenue {
			netIncome = netIncome.Add(balanceMap[acc.ID])
		} else if acc.AccountType == domain.AccountTypeExpense {
			netIncome = netIncome.Sub(balanceMap[acc.ID])
		} else if acc.AccountType == domain.AccountTypeContraRevenue {
			netIncome = netIncome.Sub(balanceMap[acc.ID])
		}
	}

	// ساخت درخت برای هر دسته (assets, liabilities, equity)
	assets := buildBalanceTree(allAccounts, balanceMap, domain.AccountTypeAsset, domain.AccountTypeContraAsset)
	liabilities := buildBalanceTree(allAccounts, balanceMap, domain.AccountTypeLiability)
	equity := buildBalanceTree(allAccounts, balanceMap, domain.AccountTypeEquity)

	// totals
	totalAssets := sumTreeRoots(assets)
	totalLiabilities := sumTreeRoots(liabilities)
	totalEquity := sumTreeRoots(equity)

	report := &domain.BalanceSheetReport{
		AsOfDate:          asOfDate,
		Assets:            assets,
		Liabilities:       liabilities,
		Equity:            equity,
		TotalAssets:       totalAssets,
		TotalLiabilities:  totalLiabilities,
		TotalEquity:       totalEquity,
		NetIncomeOfPeriod: netIncome,
	}
	// چک موازنه: assets == liabilities + equity + net_income
	rhs := totalLiabilities.Add(totalEquity).Add(netIncome)
	report.IsBalanced = totalAssets.Sub(rhs).Abs().LessThan(decimal.NewFromFloat(0.01))
	return report, nil
}

// buildBalanceTree
func buildBalanceTree(
	accounts []*domain.LedgerAccount,
	balanceMap map[uuid.UUID]decimal.Decimal,
	types ...domain.AccountType,
) []*domain.BalanceSheetItem {
	typeSet := make(map[domain.AccountType]bool, len(types))
	for _, t := range types {
		typeSet[t] = true
	}

	// همه حساب‌های مرتبط
	nodesMap := map[uuid.UUID]*domain.BalanceSheetItem{}
	relevant := []*domain.LedgerAccount{}
	for _, acc := range accounts {
		if typeSet[acc.AccountType] {
			relevant = append(relevant, acc)
			nodesMap[acc.ID] = &domain.BalanceSheetItem{
				AccountCode: acc.Code,
				AccountName: acc.Name,
				Level:       acc.Level,
				Balance:     decimal.Zero,
				Children:    []*domain.BalanceSheetItem{},
			}
		}
	}

	// اتصال parent/child
	roots := []*domain.BalanceSheetItem{}
	for _, acc := range relevant {
		node := nodesMap[acc.ID]
		// اگر postable است، balance را پر کن
		if acc.IsPostable {
			node.Balance = balanceMap[acc.ID]
		}

		if acc.ParentID == nil {
			roots = append(roots, node)
		} else if parent, ok := nodesMap[*acc.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		} else {
			// parent بیرون این نوع است — این node را به عنوان root اضافه کن
			roots = append(roots, node)
		}
	}

	// محاسبه balance non-postable از sum فرزندان
	for _, root := range roots {
		propagateBalance(root)
	}

	// فیلتر حذف node های با مانده صفر و بدون فرزند مانده‌دار
	roots = pruneZeroNodes(roots)
	return roots
}

// propagateBalance balance والد = sum فرزندان (post-order)
func propagateBalance(node *domain.BalanceSheetItem) decimal.Decimal {
	if len(node.Children) == 0 {
		return node.Balance
	}
	sum := decimal.Zero
	for _, c := range node.Children {
		sum = sum.Add(propagateBalance(c))
	}
	// node خودش هم می‌تواند balance داشته باشد (مثلاً sub-account postable)
	node.Balance = node.Balance.Add(sum)
	return node.Balance
}

// pruneZeroNodes حذف نودهای با مانده صفر (بدون فرزند مانده‌دار)
func pruneZeroNodes(nodes []*domain.BalanceSheetItem) []*domain.BalanceSheetItem {
	result := []*domain.BalanceSheetItem{}
	for _, n := range nodes {
		n.Children = pruneZeroNodes(n.Children)
		if !n.Balance.IsZero() || len(n.Children) > 0 {
			result = append(result, n)
		}
	}
	return result
}

func sumTreeRoots(roots []*domain.BalanceSheetItem) decimal.Decimal {
	sum := decimal.Zero
	for _, r := range roots {
		sum = sum.Add(r.Balance)
	}
	return sum
}

// ── ترازنامه‌ی مقایسه‌ای ────────────────────────────────────────────

// ExecuteComparative — ترازنامه‌ی جاری + ستون مقایسه (پایان سال مالی قبل).
// اگر سال قبلی نباشد، همان ترازنامه‌ی ساده برمی‌گردد (بدون ستون مقایسه).
func (uc *BalanceSheetUseCase) ExecuteComparative(
	ctx context.Context,
	tenantID, fiscalYearID uuid.UUID,
	asOfDate time.Time,
	includeNonFinal bool,
) (*domain.BalanceSheetReport, error) {
	current, err := uc.Execute(ctx, tenantID, fiscalYearID, asOfDate, includeNonFinal)
	if err != nil {
		return nil, err
	}

	// سال مالی قبل: نزدیک‌ترین سالی که قبل از شروع سال جاری تمام شده
	fy, err := uc.fy.GetByID(ctx, tenantID, fiscalYearID)
	if err != nil {
		return current, nil
	}
	years, err := uc.fy.List(ctx, tenantID)
	if err != nil {
		return current, nil
	}
	var prev *domain.FiscalYear
	for _, y := range years {
		if y.ID == fy.ID || !y.EndDate.Before(fy.StartDate) {
			continue
		}
		if prev == nil || y.EndDate.After(prev.EndDate) {
			prev = y
		}
	}
	if prev == nil {
		return current, nil
	}

	compare, err := uc.Execute(ctx, tenantID, prev.ID, prev.EndDate, includeNonFinal)
	if err != nil {
		// مقایسه اختیاری است — خطای آن نباید گزارش اصلی را بشکند
		return current, nil
	}

	cd := prev.EndDate
	current.CompareDate = &cd
	current.CompareLabel = "پایان " + prev.Name
	current.CompareTotalAssets = &compare.TotalAssets
	current.CompareTotalLiabilities = &compare.TotalLiabilities
	current.CompareTotalEquity = &compare.TotalEquity
	current.CompareNetIncome = &compare.NetIncomeOfPeriod

	mergeCompare(current.Assets, indexByCode(compare.Assets))
	mergeCompare(current.Liabilities, indexByCode(compare.Liabilities))
	mergeCompare(current.Equity, indexByCode(compare.Equity))
	return current, nil
}

func indexByCode(items []*domain.BalanceSheetItem) map[string]decimal.Decimal {
	m := map[string]decimal.Decimal{}
	var walk func([]*domain.BalanceSheetItem)
	walk = func(list []*domain.BalanceSheetItem) {
		for _, it := range list {
			m[it.AccountCode] = it.Balance
			walk(it.Children)
		}
	}
	walk(items)
	return m
}

// mergeCompare — مانده‌ی مقایسه، تفاوت و درصد تغییر را روی هر گره می‌گذارد.
// حساب‌هایی که در دوره‌ی مقایسه نبودند، مقایسه‌شان صفر است (نه nil) تا ستون خالی نماند.
func mergeCompare(items []*domain.BalanceSheetItem, prevMap map[string]decimal.Decimal) {
	for _, it := range items {
		prevBal := prevMap[it.AccountCode] // صفر اگر نبود
		pb := prevBal
		it.CompareBalance = &pb
		v := it.Balance.Sub(prevBal)
		it.Variance = &v
		if !prevBal.IsZero() {
			pct := v.Div(prevBal.Abs()).Mul(decimal.NewFromInt(100)).Round(1)
			it.VariancePercent = &pct
		}
		mergeCompare(it.Children, prevMap)
	}
}
