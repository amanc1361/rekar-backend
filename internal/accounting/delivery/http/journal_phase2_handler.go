package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

// CopyJournal POST /accounting/journal/:id/copy
func (h *Handler) CopyJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CopyJournalRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	targetFY, err := uuid.Parse(req.TargetFiscalYearID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی مقصد نامعتبر است", 400))
		return
	}
	newDate, err := time.Parse("2006-01-02", req.NewEntryDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ سند جدید نامعتبر است", 400))
		return
	}

	created, err := h.copyEntry.Execute(r.Context(), tenantID, &journal.CopyEntryInput{
		SourceEntryID:      id,
		TargetFiscalYearID: targetFY,
		NewEntryDate:       newDate,
		NewDescription:     req.NewDescription,
		CopyReference:      req.CopyReference,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.Created(w, dto.ToJournalResponse(created))
}

// ReverseJournal POST /accounting/journal/:id/reverse
func (h *Handler) ReverseJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.ReverseJournalRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	revDate, err := time.Parse("2006-01-02", req.ReversalDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ سند برگشتی نامعتبر است", 400))
		return
	}

	created, err := h.reverseEntry.Execute(r.Context(), tenantID, &journal.ReverseEntryInput{
		SourceEntryID: id,
		ReversalDate:  revDate,
		Reason:        req.Reason,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.Created(w, dto.ToJournalResponse(created))
}
