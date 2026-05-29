package reports

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo *Repo
}

func NewUseCase(repo *Repo) *UseCase { return &UseCase{repo: repo} }

func (uc *UseCase) PeriodSummary(ctx context.Context, tenantID, periodID uuid.UUID) ([]*PeriodSummaryRow, error) {
	if periodID == uuid.Nil {
		return nil, apperror.New("INVALID_PERIOD", "شناسه دوره الزامی است", 400)
	}
	return uc.repo.PeriodSummary(ctx, tenantID, periodID)
}

func (uc *UseCase) AnnualSummary(ctx context.Context, tenantID uuid.UUID, year int) ([]*AnnualSummaryRow, error) {
	if year < 1300 || year > 1500 {
		return nil, apperror.New("INVALID_YEAR", "سال نامعتبر است", 400)
	}
	return uc.repo.AnnualSummary(ctx, tenantID, year)
}

func (uc *UseCase) Insurance(ctx context.Context, tenantID, periodID uuid.UUID) ([]*InsuranceRow, error) {
	if periodID == uuid.Nil {
		return nil, apperror.New("INVALID_PERIOD", "شناسه دوره الزامی است", 400)
	}
	return uc.repo.InsuranceReport(ctx, tenantID, periodID)
}

func (uc *UseCase) Tax(ctx context.Context, tenantID, periodID uuid.UUID) ([]*TaxRow, error) {
	if periodID == uuid.Nil {
		return nil, apperror.New("INVALID_PERIOD", "شناسه دوره الزامی است", 400)
	}
	return uc.repo.TaxReport(ctx, tenantID, periodID)
}

func (uc *UseCase) BankPayment(ctx context.Context, tenantID, periodID uuid.UUID) ([]*BankPaymentRow, error) {
	if periodID == uuid.Nil {
		return nil, apperror.New("INVALID_PERIOD", "شناسه دوره الزامی است", 400)
	}
	return uc.repo.BankPayment(ctx, tenantID, periodID)
}
