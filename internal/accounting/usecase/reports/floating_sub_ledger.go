package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// FloatingSubLedgerUseCase کارت حساب یک تفصیل شناور (ریز هر تفصیل)
type FloatingSubLedgerUseCase struct {
	reports  domain.ReportRepository
	subs     domain.FloatingSubRepository
	dimTypes domain.DimensionTypeRepository
}

func NewFloatingSubLedgerUseCase(
	reports domain.ReportRepository,
	subs domain.FloatingSubRepository,
	dimTypes domain.DimensionTypeRepository,
) *FloatingSubLedgerUseCase {
	return &FloatingSubLedgerUseCase{reports: reports, subs: subs, dimTypes: dimTypes}
}

func (uc *FloatingSubLedgerUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
	floatingSubID uuid.UUID,
) (*domain.FloatingSubLedgerReport, error) {
	sub, err := uc.subs.GetByID(ctx, filter.TenantID, floatingSubID)
	if err != nil {
		return nil, apperror.New("FLOATING_SUB_NOT_FOUND", "تفصیل یافت نشد", 404)
	}

	report, err := uc.reports.FloatingSubLedgerLines(ctx, filter, floatingSubID)
	if err != nil {
		return nil, err
	}

	report.SubCode = sub.Code
	report.SubName = sub.Name
	if dimType, err := uc.dimTypes.GetByID(ctx, filter.TenantID, sub.DimensionTypeID); err == nil && dimType != nil {
		report.DimensionType = dimType.Name
	}
	return report, nil
}
