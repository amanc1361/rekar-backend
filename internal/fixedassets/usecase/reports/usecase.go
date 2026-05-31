package reports

import (
	"context"

	"github.com/google/uuid"
)

type UseCase struct {
	repo *Repo
}

func NewUseCase(repo *Repo) *UseCase { return &UseCase{repo: repo} }

func (uc *UseCase) AssetRegister(ctx context.Context, tenantID uuid.UUID, categoryID *uuid.UUID, status string) ([]*AssetRegisterRow, error) {
	return uc.repo.AssetRegister(ctx, tenantID, categoryID, status)
}

func (uc *UseCase) AssetAging(ctx context.Context, tenantID uuid.UUID) ([]*AssetAgingBucket, error) {
	return uc.repo.AssetAging(ctx, tenantID)
}

func (uc *UseCase) DisposalSummary(ctx context.Context, tenantID uuid.UUID, startDate, endDate string) (*DisposalSummaryResult, error) {
	return uc.repo.DisposalSummary(ctx, tenantID, startDate, endDate)
}
