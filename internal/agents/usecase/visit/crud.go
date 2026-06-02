// Package visit — ثبت و گزارش‌گیری ویزیت‌های ویزیتور
package visit

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateVisitInput,
) (*domain.VisitLog, error) {
	// چک: agent باید دسترسی portal داشته باشد (visitor یا sales_rep)
	agent, err := uc.repo.GetAgent(ctx, in.TenantID, in.AgentID)
	if err != nil {
		return nil, err
	}
	if agent.AgentType == domain.AgentMarketer {
		return nil, apperror.New("MARKETER_NO_VISITS",
			"بازاریاب‌ها نمی‌توانند ویزیت ثبت کنند", 400)
	}
	if in.Outcome == "" {
		return nil, apperror.New("MISSING_OUTCOME", "نتیجه ویزیت الزامی است", 400)
	}
	if in.VisitDate.IsZero() {
		in.VisitDate = time.Now().Truncate(24 * time.Hour)
	}
	return uc.repo.CreateVisit(ctx, in)
}

func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.VisitLog, error) {
	return uc.repo.GetVisit(ctx, tenantID, id)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteVisit(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.VisitFilters,
) ([]*domain.VisitLog, error) {
	return uc.repo.ListVisits(ctx, tenantID, filters)
}

// AgentStats — آمار خلاصه عملکرد یک ویزیتور در بازه‌ی زمانی
type AgentStats struct {
	TotalVisits       int     `json:"total_visits"`
	WithOrderVisits   int     `json:"with_order_visits"`
	ConversionPercent float64 `json:"conversion_percent"`
}

func (uc *UseCase) GetAgentStats(
	ctx context.Context, tenantID, agentID uuid.UUID, from, to time.Time,
) (*AgentStats, error) {
	total, withOrder, err := uc.repo.CountVisitsByDateRange(ctx, tenantID, agentID, from, to)
	if err != nil {
		return nil, err
	}
	stats := &AgentStats{
		TotalVisits:     total,
		WithOrderVisits: withOrder,
	}
	if total > 0 {
		stats.ConversionPercent = float64(withOrder) / float64(total) * 100
	}
	return stats, nil
}
