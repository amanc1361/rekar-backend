package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ReportsUseCase — wrapper روی ReportsRepo با validation تاریخ و پیش‌فرض‌ها
type ReportsUseCase struct {
	repo *repository.ReportsRepo
	variance VarianceProvider // nil-safe — SetVarianceRepo
}

func NewReportsUseCase(repo *repository.ReportsRepo) *ReportsUseCase {
	return &ReportsUseCase{repo: repo}
}

// normalizeRange — اگر from/to خالی باشد، ۳۰ روز اخیر را برگردان
// و چک کن from <= to
func normalizeRange(from, to time.Time) (time.Time, time.Time, error) {
	if to.IsZero() {
		to = time.Now()
	}
	if from.IsZero() {
		from = to.AddDate(0, 0, -30)
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, apperror.New("INVALID_DATE_RANGE",
			"تاریخ شروع نمی‌تواند پس از تاریخ پایان باشد", 400)
	}
	return from, to, nil
}

func (uc *ReportsUseCase) ProductionCost(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*repository.ProductionCostRow, error) {
	f, t, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	return uc.repo.ProductionCost(ctx, tenantID, f, t)
}

func (uc *ReportsUseCase) WastageAnalysis(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*repository.WastageRow, error) {
	f, t, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	return uc.repo.WastageAnalysis(ctx, tenantID, f, t)
}

func (uc *ReportsUseCase) MaterialConsumption(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*repository.MaterialConsumptionRow, error) {
	f, t, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	return uc.repo.MaterialConsumption(ctx, tenantID, f, t)
}

func (uc *ReportsUseCase) InProgressOrders(ctx context.Context, tenantID uuid.UUID) ([]*repository.InProgressRow, error) {
	return uc.repo.InProgressOrders(ctx, tenantID)
}

// Dashboard — نمای کلی وضعیت تولید
func (uc *ReportsUseCase) Dashboard(ctx context.Context, tenantID uuid.UUID) (*domain.ProductionDashboard, error) {
	return uc.repo.Dashboard(ctx, tenantID)
}


// VarianceProvider — محاسبه‌ی انحراف یک سفارش تولید
type VarianceProvider interface {
	OrderVariance(ctx context.Context, tenantID, orderID uuid.UUID) (*domain.ProductionVariance, error)
}

// SetVarianceRepo — تزریق
func (uc *ReportsUseCase) SetVarianceRepo(v VarianceProvider) { uc.variance = v }

// OrderVariance — انحراف برنامه در برابر واقعی برای یک سفارش تولید
func (uc *ReportsUseCase) OrderVariance(
	ctx context.Context, tenantID, orderID uuid.UUID,
) (*domain.ProductionVariance, error) {
	if uc.variance == nil {
		return nil, apperror.New("NOT_AVAILABLE", "گزارش انحراف در دسترس نیست", 503)
	}
	return uc.variance.OrderVariance(ctx, tenantID, orderID)
}
