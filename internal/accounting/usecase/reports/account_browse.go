package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// AccountBrowseUseCase مرور حساب‌ها — درخت حساب با مانده در هر سطح
type AccountBrowseUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
}

func NewAccountBrowseUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
) *AccountBrowseUseCase {
	return &AccountBrowseUseCase{reports: reports, accounts: accounts}
}

// BrowseNode درختی با مانده
type BrowseNode struct {
	*domain.AccountBrowseRow
	Children []*BrowseNode
}

func (uc *AccountBrowseUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
) ([]*BrowseNode, error) {
	// مانده‌ی همه حساب‌های postable
	balances, err := uc.reports.AccountBalances(ctx, filter, nil)
	if err != nil {
		return nil, err
	}

	balanceMap := make(map[uuid.UUID]*domain.TrialBalanceRow, len(balances))
	for _, b := range balances {
		balanceMap[b.AccountID] = b
	}

	// همه حساب‌ها
	allAccounts, err := uc.accounts.GetTree(ctx, filter.TenantID)
	if err != nil {
		return nil, err
	}

	// ساخت نودها
	nodesMap := map[uuid.UUID]*BrowseNode{}
	for _, acc := range allAccounts {
		row := &domain.AccountBrowseRow{
			AccountID:   acc.ID,
			AccountCode: acc.Code,
			AccountName: acc.Name,
			AccountType: acc.AccountType,
			Level:       acc.Level,
			ParentID:    acc.ParentID,
		}
		if b, ok := balanceMap[acc.ID]; ok {
			row.OpeningDebit = b.OpeningDebit
			row.OpeningCredit = b.OpeningCredit
			row.PeriodDebit = b.PeriodDebit
			row.PeriodCredit = b.PeriodCredit
			row.ClosingDebit = b.ClosingDebit
			row.ClosingCredit = b.ClosingCredit
		}
		nodesMap[acc.ID] = &BrowseNode{
			AccountBrowseRow: row,
			Children:         []*BrowseNode{},
		}
	}

	roots := []*BrowseNode{}
	for _, acc := range allAccounts {
		node := nodesMap[acc.ID]
		if acc.ParentID == nil {
			roots = append(roots, node)
		} else if parent, ok := nodesMap[*acc.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		}
	}

	// propagate balances from children
	for _, root := range roots {
		propagateBrowseBalance(root)
	}

	// محاسبه net_balance
	for _, root := range roots {
		walkNetBalance(root)
	}

	return roots, nil
}

func propagateBrowseBalance(node *BrowseNode) {
	if len(node.Children) == 0 {
		return
	}
	totalOpDeb, totalOpCr := decimal.Zero, decimal.Zero
	totalPrDeb, totalPrCr := decimal.Zero, decimal.Zero
	totalClDeb, totalClCr := decimal.Zero, decimal.Zero
	for _, c := range node.Children {
		propagateBrowseBalance(c)
		totalOpDeb = totalOpDeb.Add(c.OpeningDebit)
		totalOpCr = totalOpCr.Add(c.OpeningCredit)
		totalPrDeb = totalPrDeb.Add(c.PeriodDebit)
		totalPrCr = totalPrCr.Add(c.PeriodCredit)
		totalClDeb = totalClDeb.Add(c.ClosingDebit)
		totalClCr = totalClCr.Add(c.ClosingCredit)
	}
	// والد non-postable خودش value ندارد، فقط جمع فرزندان
	node.OpeningDebit = totalOpDeb
	node.OpeningCredit = totalOpCr
	node.PeriodDebit = totalPrDeb
	node.PeriodCredit = totalPrCr
	node.ClosingDebit = totalClDeb
	node.ClosingCredit = totalClCr
}

func walkNetBalance(node *BrowseNode) {
	node.NetBalance = node.ClosingDebit.Sub(node.ClosingCredit)
	for _, c := range node.Children {
		walkNetBalance(c)
	}
}
