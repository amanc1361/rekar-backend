package chart_of_accounts

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// SearchUseCase — autocomplete سرفصل برای فرم سند
// کاربر می‌تواند کد یا نام را بزند، نتایج relevant برمی‌گردد
type SearchUseCase struct {
	accounts domain.AccountRepository
}

func NewSearchUseCase(accounts domain.AccountRepository) *SearchUseCase {
	return &SearchUseCase{accounts: accounts}
}

// Execute
// onlyPostable=true: فقط برگ‌ها (برای فرم سند)
// onlyPostable=false: همه (برای انتخاب parent)
func (uc *SearchUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	query string,
	onlyPostable bool,
	level *int,
	limit int,
) ([]*domain.LedgerAccount, error) {
	query = strings.TrimSpace(query)
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	results, err := uc.accounts.Search(ctx, tenantID, query, level, limit)
	if err != nil {
		return nil, err
	}
	if onlyPostable {
		filtered := make([]*domain.LedgerAccount, 0, len(results))
		for _, a := range results {
			if a.IsPostable && a.IsActive {
				filtered = append(filtered, a)
			}
		}
		return filtered, nil
	}
	return results, nil
}
