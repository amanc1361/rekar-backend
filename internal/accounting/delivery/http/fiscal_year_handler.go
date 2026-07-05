package http

import (
	"net/http"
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

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// CreateFiscalYear POST /accounting/fiscal-years
func (h *Handler) CreateFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateFiscalYearRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}

	created, err := h.fiscalYear.Create(r.Context(), &domain.CreateFiscalYearInput{
		TenantID: tenantID, Name: req.Name,
		Description: optionalString(req.Description),
		StartDate:   startDate, EndDate: endDate,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToFiscalYearResponse(created))
}

// ListFiscalYears GET /accounting/fiscal-years
func (h *Handler) ListFiscalYears(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	results, err := h.fiscalYear.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.FiscalYearResponse, 0, len(results))
	for _, fy := range results {
		out = append(out, dto.ToFiscalYearResponse(fy))
	}
	response.OK(w, out)
}

// GetActiveFiscalYear GET /accounting/fiscal-years/active
func (h *Handler) GetActiveFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	fy, err := h.fiscalYear.GetActive(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if fy == nil {
		response.OK(w, nil)
		return
	}
	response.OK(w, dto.ToFiscalYearResponse(fy))
}

// GetFiscalYear GET /accounting/fiscal-years/:id
func (h *Handler) GetFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	fy, err := h.fiscalYear.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFiscalYearResponse(fy))
}

// UpdateFiscalYear PUT /accounting/fiscal-years/:id
func (h *Handler) UpdateFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateFiscalYearRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}

	updated, err := h.fiscalYear.Update(r.Context(), tenantID, id, req.Name, startDate, endDate, optionalString(req.Description), userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFiscalYearResponse(updated))
}

// DeleteFiscalYear DELETE /accounting/fiscal-years/:id
func (h *Handler) DeleteFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	if err := h.fiscalYear.Delete(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// CloseFiscalYear POST /accounting/fiscal-years/:id/close
func (h *Handler) CloseFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	if err := h.fiscalYear.Close(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ReopenFiscalYear POST /accounting/fiscal-years/:id/reopen
func (h *Handler) ReopenFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	if err := h.fiscalYear.Reopen(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}
