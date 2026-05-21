package chart_of_accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// AccountNode گره درخت — سرفصل + فرزندان
type AccountNode struct {
	*domain.LedgerAccount
	Children []*AccountNode
}

// GetTreeUseCase برگرداندن نقشه حساب به صورت درخت
type GetTreeUseCase struct {
	accounts domain.AccountRepository
}

func NewGetTreeUseCase(accounts domain.AccountRepository) *GetTreeUseCase {
	return &GetTreeUseCase{accounts: accounts}
}

// Execute همه را flat می‌گیرد و درخت می‌سازد
func (uc *GetTreeUseCase) Execute(ctx context.Context, tenantID uuid.UUID) ([]*AccountNode, error) {
	flat, err := uc.accounts.GetTree(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// ساخت درخت در یک pass: همه را در map قرار می‌دهیم، بعد parent → child اتصال می‌دهیم
	nodeMap := make(map[uuid.UUID]*AccountNode, len(flat))
	for _, a := range flat {
		nodeMap[a.ID] = &AccountNode{LedgerAccount: a, Children: []*AccountNode{}}
	}

	roots := []*AccountNode{}
	for _, a := range flat {
		node := nodeMap[a.ID]
		if a.ParentID == nil {
			roots = append(roots, node)
		} else if parent, ok := nodeMap[*a.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		}
	}

	return roots, nil
}
