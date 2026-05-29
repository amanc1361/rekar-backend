package posting

import (
	"context"

	"github.com/google/uuid"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
)

// fyFinderAdapter — پیاده‌سازی FiscalYearFinder با استفاده از accounting.FiscalYearRepository
type fyFinderAdapter struct {
	repo accdomain.FiscalYearRepository
}

func NewFYFinder(repo accdomain.FiscalYearRepository) FiscalYearFinder {
	return &fyFinderAdapter{repo: repo}
}

func (a *fyFinderAdapter) GetActive(ctx context.Context, tenantID uuid.UUID) (*FYRef, error) {
	fy, err := a.repo.GetActive(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if fy == nil {
		return nil, nil
	}
	return &FYRef{ID: fy.ID}, nil
}
