package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

// CreateRecurring POST /accounting/recurring
func (h *Handler) CreateRecurring(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateRecurringRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	templateID, err := uuid.Parse(req.TemplateID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_TEMPLATE_ID", "شناسه‌ی قالب نامعتبر است", 400))
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}

	in := &domain.CreateRecurringInput{
		TenantID:       tenantID,
		TemplateID:     templateID,
		Name:           req.Name,
		Frequency:      domain.RecurringFrequency(req.Frequency),
		DayOfMonth:     req.DayOfMonth,
		DayOfWeek:      req.DayOfWeek,
		StartDate:      startDate,
		VariableValues: req.VariableValues,
	}
	if req.EndDate != "" {
		endDate, err := time.Parse("2006-01-02", req.EndDate)
		if err == nil {
			in.EndDate = &endDate
		}
	}
	if in.VariableValues == nil {
		in.VariableValues = map[string]string{}
	}

	created, err := h.recurringCRUD.Create(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToRecurringResponse(created))
}

// ListRecurrings GET /accounting/recurring
func (h *Handler) ListRecurrings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	activeOnly, _ := strconv.ParseBool(r.URL.Query().Get("active_only"))
	results, err := h.recurringCRUD.List(r.Context(), tenantID, activeOnly)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.RecurringEntryResponse, 0, len(results))
	for _, rec := range results {
		out = append(out, dto.ToRecurringResponse(rec))
	}
	response.OK(w, out)
}

// DeleteRecurring DELETE /accounting/recurring/:id
func (h *Handler) DeleteRecurring(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.recurringCRUD.Delete(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// RunDueRecurrings POST /accounting/recurring/run-due
// اجرای دستی همه‌ی recurring های due شده
func (h *Handler) RunDueRecurrings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	results, err := h.runDue.Execute(r.Context(), tenantID, time.Now(), userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	resp := dto.RunDueResponse{
		Results:  make([]dto.RunDueResultDTO, 0, len(results)),
		TotalRun: len(results),
	}
	for _, res := range results {
		dtoRes := dto.RunDueResultDTO{
			RecurringID: res.RecurringID.String(),
			Name:        res.Name,
			Success:     res.Success,
			Error:       res.Error,
		}
		if res.JournalID != nil {
			s := res.JournalID.String()
			dtoRes.JournalID = &s
		}
		if res.Success {
			resp.Successful++
		} else {
			resp.Failed++
		}
		resp.Results = append(resp.Results, dtoRes)
	}
	response.OK(w, resp)
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// GetRecurring GET /accounting/recurring/:id
func (h *Handler) GetRecurring(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	rec, err := h.recurringCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToRecurringResponse(rec))
}

// UpdateRecurring PUT /accounting/recurring/:id
func (h *Handler) UpdateRecurring(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateRecurringRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	templateID, err := uuid.Parse(req.TemplateID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_TEMPLATE_ID", "شناسه‌ی قالب نامعتبر است", 400))
		return
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}

	in := &domain.CreateRecurringInput{
		TenantID:       tenantID,
		TemplateID:     templateID,
		Name:           req.Name,
		Frequency:      domain.RecurringFrequency(req.Frequency),
		DayOfMonth:     req.DayOfMonth,
		DayOfWeek:      req.DayOfWeek,
		StartDate:      startDate,
		VariableValues: req.VariableValues,
	}
	if req.EndDate != "" {
		if endDate, err := time.Parse("2006-01-02", req.EndDate); err == nil {
			in.EndDate = &endDate
		}
	}
	if in.VariableValues == nil {
		in.VariableValues = map[string]string{}
	}

	updated, err := h.recurringCRUD.Update(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToRecurringResponse(updated))
}
