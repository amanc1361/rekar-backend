package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ProfitLossUseCase صورت سود و زیان برای بازه‌ی مشخص
type ProfitLossUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
}

func NewProfitLossUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
) *ProfitLossUseCase {
	return &ProfitLossUseCase{reports: reports, accounts: accounts}
}

func (uc *ProfitLossUseCase) Execute(
	ctx context.Context,
	tenantID, fiscalYearID uuid.UUID,
	fromDate, toDate time.Time,
	includeNonFinal bool,
) (*domain.PnLReport, error) {
	filter := domain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fiscalYearID,
		FromDate:        &fromDate,
		ToDate:          &toDate,
		IncludeNonFinal: includeNonFinal,
	}

	balances, err := uc.reports.AccountBalances(ctx, filter, nil)
	if err != nil {
		return nil, err
	}

	// balance map (just period values for income statement)
	balanceMap := make(map[uuid.UUID]decimal.Decimal, len(balances))
	for _, b := range balances {
		switch b.AccountType {
		case domain.AccountTypeRevenue:
			// revenue طبیعت credit → مانده‌ی مثبت = credit - debit
			balanceMap[b.AccountID] = b.PeriodCredit.Sub(b.PeriodDebit)
		case domain.AccountTypeExpense:
			// expense طبیعت debit → مانده‌ی مثبت = debit - credit
			balanceMap[b.AccountID] = b.PeriodDebit.Sub(b.PeriodCredit)
		case domain.AccountTypeContraRevenue:
			balanceMap[b.AccountID] = b.PeriodDebit.Sub(b.PeriodCredit)
		}
	}

	allAccounts, err := uc.accounts.GetTree(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// revenues = revenue - contra_revenue (در tree جدا نمایش می‌دهیم)
	revenueAccounts := filterAccountsByType(allAccounts, domain.AccountTypeRevenue, domain.AccountTypeContraRevenue)
	expenseAccounts := filterAccountsByType(allAccounts, domain.AccountTypeExpense)

	revenues := buildPnLTree(revenueAccounts, balanceMap)
	expenses := buildPnLTree(expenseAccounts, balanceMap)

	totalRevenue := sumPnLRoots(revenues)
	totalExpense := sumPnLRoots(expenses)
	netIncome := totalRevenue.Sub(totalExpense)

	return &domain.PnLReport{
		FromDate:     fromDate,
		ToDate:       toDate,
		Revenues:     revenues,
		Expenses:     expenses,
		TotalRevenue: totalRevenue,
		TotalExpense: totalExpense,
		NetIncome:    netIncome,
	}, nil
}

// ExecuteComparative — صورت سود و زیان مقایسه‌ای دوره‌به‌دوره.
// دوره‌ی جاری و دوره‌ی مقایسه را اجرا می‌کند و نتایج را بر اساس کد حساب ادغام می‌کند.
func (uc *ProfitLossUseCase) ExecuteComparative(
	ctx context.Context,
	tenantID, fiscalYearID uuid.UUID,
	fromDate, toDate time.Time,
	compareFiscalYearID uuid.UUID,
	compareFromDate, compareToDate time.Time,
	includeNonFinal bool,
) (*domain.PnLReport, error) {
	// دوره‌ی جاری
	current, err := uc.Execute(ctx, tenantID, fiscalYearID, fromDate, toDate, includeNonFinal)
	if err != nil {
		return nil, err
	}
	// دوره‌ی مقایسه (ممکن است سال مالی متفاوتی باشد)
	compare, err := uc.Execute(ctx, tenantID, compareFiscalYearID, compareFromDate, compareToDate, includeNonFinal)
	if err != nil {
		return nil, err
	}

	// نگاشت کد حساب → مبلغ دوره‌ی مقایسه (برای درآمد و هزینه)
	compareMap := map[string]decimal.Decimal{}
	collectPnLAmounts(compare.Revenues, compareMap)
	collectPnLAmounts(compare.Expenses, compareMap)

	// ادغام مبلغ مقایسه + محاسبه‌ی variance در درختان جاری
	mergeCompareIntoTree(current.Revenues, compareMap)
	mergeCompareIntoTree(current.Expenses, compareMap)

	current.IsComparative = true
	current.CompareFromDate = compareFromDate
	current.CompareToDate = compareToDate
	current.CompareTotalRevenue = compare.TotalRevenue
	current.CompareTotalExpense = compare.TotalExpense
	current.CompareNetIncome = compare.NetIncome
	return current, nil
}

// collectPnLAmounts — مبلغ هر گره را بر اساس کد حساب در نگاشت جمع می‌کند
func collectPnLAmounts(nodes []*domain.PnLItem, out map[string]decimal.Decimal) {
	for _, n := range nodes {
		out[n.AccountCode] = n.Amount
		if len(n.Children) > 0 {
			collectPnLAmounts(n.Children, out)
		}
	}
}

// mergeCompareIntoTree — مبلغ دوره‌ی مقایسه را در هر گره قرار می‌دهد و تفاوت/درصد را محاسبه می‌کند
func mergeCompareIntoTree(nodes []*domain.PnLItem, compareMap map[string]decimal.Decimal) {
	for _, n := range nodes {
		cmp := compareMap[n.AccountCode] // اگر نبود، صفر
		n.CompareAmount = cmp
		n.Variance = n.Amount.Sub(cmp)
		if !cmp.IsZero() {
			n.VariancePercent = n.Variance.Div(cmp.Abs()).Mul(decimal.NewFromInt(100)).Round(2)
		}
		if len(n.Children) > 0 {
			mergeCompareIntoTree(n.Children, compareMap)
		}
	}
}

func filterAccountsByType(accounts []*domain.LedgerAccount, types ...domain.AccountType) []*domain.LedgerAccount {
	typeSet := make(map[domain.AccountType]bool, len(types))
	for _, t := range types {
		typeSet[t] = true
	}
	result := []*domain.LedgerAccount{}
	for _, acc := range accounts {
		if typeSet[acc.AccountType] {
			result = append(result, acc)
		}
	}
	return result
}

func buildPnLTree(
	accounts []*domain.LedgerAccount,
	balanceMap map[uuid.UUID]decimal.Decimal,
) []*domain.PnLItem {
	nodesMap := map[uuid.UUID]*domain.PnLItem{}
	for _, acc := range accounts {
		nodesMap[acc.ID] = &domain.PnLItem{
			AccountCode: acc.Code,
			AccountName: acc.Name,
			Level:       acc.Level,
			Amount:      decimal.Zero,
			Children:    []*domain.PnLItem{},
		}
	}

	roots := []*domain.PnLItem{}
	for _, acc := range accounts {
		node := nodesMap[acc.ID]
		if acc.IsPostable {
			node.Amount = balanceMap[acc.ID]
		}
		if acc.ParentID == nil {
			roots = append(roots, node)
		} else if parent, ok := nodesMap[*acc.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}

	for _, root := range roots {
		propagatePnL(root)
	}

	roots = prunePnLZero(roots)
	return roots
}

func propagatePnL(node *domain.PnLItem) decimal.Decimal {
	if len(node.Children) == 0 {
		return node.Amount
	}
	sum := decimal.Zero
	for _, c := range node.Children {
		sum = sum.Add(propagatePnL(c))
	}
	node.Amount = node.Amount.Add(sum)
	return node.Amount
}

func prunePnLZero(nodes []*domain.PnLItem) []*domain.PnLItem {
	result := []*domain.PnLItem{}
	for _, n := range nodes {
		n.Children = prunePnLZero(n.Children)
		if !n.Amount.IsZero() || len(n.Children) > 0 {
			result = append(result, n)
		}
	}
	return result
}

func sumPnLRoots(roots []*domain.PnLItem) decimal.Decimal {
	sum := decimal.Zero
	for _, r := range roots {
		sum = sum.Add(r.Amount)
	}
	return sum
}
