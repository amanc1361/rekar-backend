package http

import (
	"github.com/go-chi/chi/v5"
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
	// دقیقاً یکی از سه حالت انتخاب
	byDate := req.FromDate != "" && req.ToDate != ""
	byNumber := req.FromNumber != nil && req.ToNumber != nil
	byList := len(req.EntryIDs) > 0
	modes := 0
	for _, m := range []bool{byDate, byNumber, byList} {
		if m {
			modes++
		}
	}
	if modes != 1 {
		response.Error(w, apperror.New("INVALID_SELECTION",
			"یکی از این‌ها را مشخص کنید: بازه‌ی تاریخ، بازه‌ی شماره سند، یا اسناد انتخاب‌شده", 400))
		return
	}
	var from, to time.Time
	if byDate {
		if from, err = time.Parse("2006-01-02", req.FromDate); err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
			return
		}
		if to, err = time.Parse("2006-01-02", req.ToDate); err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
			return
		}
	}
	if byNumber && *req.FromNumber > *req.ToNumber {
		response.Error(w, apperror.New("INVALID_RANGE", "شماره‌ی شروع از شماره‌ی پایان بزرگ‌تر است", 400))
		return
	}
	ids, err := parseUUIDs(req.EntryIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	in := &domain.AggregateEntriesInput{
		Status:       domain.JournalStatus(req.Status),
		TenantID:     tenantID,
		FiscalYearID: fyID,
		FromDate:     from,
		ToDate:       to,
		FromNumber:   req.FromNumber,
		ToNumber:     req.ToNumber,
		EntryIDs:     ids,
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

func (h *Handler) UndoAggregation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	n, err := h.aggregate.Undo(r.Context(), contextkey.TenantID(r.Context()), id, contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"restored": n})
}
