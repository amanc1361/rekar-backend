package reports

import (
	"context"
	"sort"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// SubsidiaryLedgerUseCase دفتر معین — per account, grouped by dimension
type SubsidiaryLedgerUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
	dimTypes domain.DimensionTypeRepository
}

func NewSubsidiaryLedgerUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
) *SubsidiaryLedgerUseCase {
	return &SubsidiaryLedgerUseCase{
		reports: reports, accounts: accounts, dimTypes: dimTypes,
	}
}

func (uc *SubsidiaryLedgerUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID, dimensionTypeID uuid.UUID,
) (*domain.SubsidiaryLedgerReport, error) {
	acc, err := uc.accounts.GetByID(ctx, filter.TenantID, accountID)
	if err != nil {
		return nil, err
	}
	dimType, err := uc.dimTypes.GetByID(ctx, filter.TenantID, dimensionTypeID)
	if err != nil {
		return nil, apperror.New("DIMENSION_TYPE_NOT_FOUND",
			"dimension type not found", 400)
	}

	groupsMap, err := uc.reports.SubsidiaryLedgerLines(ctx, filter, accountID, dimensionTypeID)
	if err != nil {
		return nil, err
	}

	// تبدیل به slice و سورت بر اساس groupLabel
	groups := make([]*domain.SubsidiaryLedgerGroup, 0, len(groupsMap))
	for _, g := range groupsMap {
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].GroupLabel < groups[j].GroupLabel
	})

	return &domain.SubsidiaryLedgerReport{
		AccountID:   acc.ID,
		AccountCode: acc.Code,
		AccountName: acc.Name,
		GroupBy:     dimType.Code,
		Groups:      groups,
	}, nil
}
