package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

// AggregateEntries POST /accounting/aggregations
func (h *Handler) AggregateEntries(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.AggregateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	fyID, err := uuid.Parse(req.FiscalYearID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	from, err := time.Parse("2006-01-02", req.FromDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	to, err := time.Parse("2006-01-02", req.ToDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}

	in := &domain.AggregateEntriesInput{
		TenantID:     tenantID,
		FiscalYearID: fyID,
		FromDate:     from,
		ToDate:       to,
		Period:       domain.AggregationPeriod(req.Period),
		Description:  req.Description,
	}
	if req.OnlyAccountID != "" {
		accID, err := uuid.Parse(req.OnlyAccountID)
		if err == nil {
			in.OnlyAccountID = &accID
		}
	}

	result, err := h.aggregate.Execute(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	resp := dto.AggregateResponse{
		AggregateEntry: dto.ToJournalResponse(result.AggregateEntry),
		SourceCount:    result.SourceCount,
		TotalAmount:    result.TotalAmount.String(),
	}
	response.Created(w, resp)
}
