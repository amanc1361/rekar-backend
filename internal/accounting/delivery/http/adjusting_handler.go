package http

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ── List by FY ───────────────────────────────────────────────────

func (h *Handler) ListAdjustingEntries(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyParam := q.Get("fy")
	if fyParam == "" {
		response.Error(w, apperror.New("MISSING_FY", "پارامتر fy الزامی است", 400))
		return
	}
	fyID, err := uuid.Parse(fyParam)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fy نامعتبر", 400))
		return
	}

	var status *domain.AdjustmentStatus
	if s := q.Get("status"); s != "" {
		st := domain.AdjustmentStatus(s)
		status = &st
	}

	items, err := h.adjustingCRUD.List(r.Context(), tenantID, fyID, status)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.AdjustingEntryResponse, len(items))
	for i, it := range items {
		out[i] = dto.ToAdjustingResponse(it)
	}
	response.OK(w, out)
}

// ── Get ──────────────────────────────────────────────────────────

func (h *Handler) GetAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	a, err := h.adjustingCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAdjustingResponse(a))
}

// ── Create ───────────────────────────────────────────────────────

func (h *Handler) CreateAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateAdjustingRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده‌های ورودی نامعتبر: "+err.Error(), 400))
		return
	}

	a, err := h.adjustingCRUD.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAdjustingResponse(a))
}

// ── Update ───────────────────────────────────────────────────────

func (h *Handler) UpdateAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateAdjustingRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	in, err := req.ToDomain()
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده‌های ورودی نامعتبر: "+err.Error(), 400))
		return
	}

	a, err := h.adjustingCRUD.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAdjustingResponse(a))
}

// ── Delete ───────────────────────────────────────────────────────

func (h *Handler) DeleteAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.adjustingCRUD.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ── Cancel ───────────────────────────────────────────────────────

func (h *Handler) CancelAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.adjustingCRUD.Cancel(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"cancelled": true})
}

// ── Execute ──────────────────────────────────────────────────────

func (h *Handler) ExecuteAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.adjustingExecute.Execute(r.Context(), tenantID, id, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, map[string]any{
		"executed":         true,
		"journal_entry_id": entry.ID,
		"document_number":  entry.DocumentNumber,
		"journal_number":   entry.JournalNumber,
	})
}

// ── Reverse ──────────────────────────────────────────────────────

func (h *Handler) ReverseAdjustingEntry(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.adjustingReverse.Execute(r.Context(), tenantID, id, userID, nil)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, map[string]any{
		"reversed":         true,
		"journal_entry_id": entry.ID,
		"document_number":  entry.DocumentNumber,
	})
}

// ── List Schedules ───────────────────────────────────────────────

func (h *Handler) ListAdjustingSchedules(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	scheds, err := h.adjustingCRUD.ListSchedules(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.AdjustmentScheduleResponse, len(scheds))
	for i, s := range scheds {
		out[i] = dto.ToAdjScheduleResponse(s)
	}
	response.OK(w, out)
}
