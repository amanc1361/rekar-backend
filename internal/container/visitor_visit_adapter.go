package container

import (
	"context"
	"time"

	"github.com/google/uuid"
	agentsdomain "github.com/saas-accounting/backend/internal/agents/domain"
	visituc "github.com/saas-accounting/backend/internal/agents/usecase/visit"
	visitorportalhttp "github.com/saas-accounting/backend/internal/visitor_portal/delivery/http"
)

// visitorVisitAdapter — Phase 4.3: pivot agents visit UC به VisitWriter visitor_portal
type visitorVisitAdapter struct {
	visitUC *visituc.UseCase
}

var _ visitorportalhttp.VisitWriter = (*visitorVisitAdapter)(nil)

func (a *visitorVisitAdapter) Create(
	ctx context.Context, in *visitorportalhttp.VisitInput,
) (*visitorportalhttp.VisitDTO, error) {
	// adapt input
	dIn := &agentsdomain.CreateVisitInput{
		TenantID:          in.TenantID,
		AgentID:           in.AgentID,
		CustomerID:        in.CustomerID,
		VisitDate:         in.VisitDate,
		VisitTime:         in.VisitTime,
		DurationMinutes:   in.DurationMinutes,
		Outcome:           agentsdomain.VisitOutcome(in.Outcome),
		RelatedSalesDocID: in.RelatedSalesDocID,
		Notes:             in.Notes,
		LocationAddress:   in.LocationAddress,
		Latitude:          in.Latitude,
		Longitude:         in.Longitude,
		AccuracyMeters:    in.AccuracyMeters,
		// CreatedBy: visitor خود کاربر نیست؛ از uuid.Nil استفاده می‌کنیم
		CreatedBy: uuid.Nil,
	}
	if in.Latitude != nil && in.Longitude != nil {
		now := time.Now()
		dIn.LocationRecordedAt = &now
	}

	v, err := a.visitUC.Create(ctx, dIn)
	if err != nil {
		return nil, err
	}
	return toVisitDTO(v), nil
}

func (a *visitorVisitAdapter) ListMine(
	ctx context.Context, tenantID, agentID uuid.UUID,
	fromDate, toDate *time.Time, limit int,
) ([]visitorportalhttp.VisitDTO, error) {
	list, err := a.visitUC.List(ctx, tenantID, agentsdomain.VisitFilters{
		AgentID:  &agentID,
		FromDate: fromDate,
		ToDate:   toDate,
		Limit:    limit,
	})
	if err != nil {
		return nil, err
	}
	result := make([]visitorportalhttp.VisitDTO, 0, len(list))
	for _, v := range list {
		result = append(result, *toVisitDTO(v))
	}
	return result, nil
}

func toVisitDTO(v *agentsdomain.VisitLog) *visitorportalhttp.VisitDTO {
	dto := &visitorportalhttp.VisitDTO{
		ID:                 v.ID,
		CustomerID:         v.CustomerID,
		CustomerName:       v.CustomerName,
		VisitDate:          v.VisitDate.Format("2006-01-02"),
		DurationMinutes:    v.DurationMinutes,
		Outcome:            string(v.Outcome),
		RelatedSalesDocID:  v.RelatedSalesDocID,
		Notes:              v.Notes,
		LocationAddress:    v.LocationAddress,
		AccuracyMeters:     v.AccuracyMeters,
		LocationRecordedAt: v.LocationRecordedAt,
		CreatedAt:          v.CreatedAt,
	}
	if v.VisitTime != nil {
		s := v.VisitTime.Format("15:04")
		dto.VisitTime = &s
	}
	if v.Latitude != nil {
		s := v.Latitude.String()
		dto.Latitude = &s
	}
	if v.Longitude != nil {
		s := v.Longitude.String()
		dto.Longitude = &s
	}
	return dto
}
