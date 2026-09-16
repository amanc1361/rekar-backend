package http

import (
	"time"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ── Soft Delete ──────────────────────────────────────────────────

type softDeleteRequest struct {
	Reason string `json:"reason"`
}

// SoftDeleteJournal POST /accounting/journal/{id}/soft-delete
func (h *Handler) SoftDeleteJournal(w http.ResponseWriter, r *http.Request) {
	entryID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req softDeleteRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	if err := h.softDelete.Execute(r.Context(), journal.SoftDeleteInput{
		TenantID: tenantID, EntryID: entryID, UserID: userID, Reason: req.Reason,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// RestoreJournal POST /accounting/journal/{id}/restore
func (h *Handler) RestoreJournal(w http.ResponseWriter, r *http.Request) {
	entryID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	if err := h.restoreEntry.Execute(r.Context(), tenantID, entryID, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"restored": true})
}

// ListDeletedJournals GET /accounting/journal/deleted?fy=...&page=...&per_page=...
func (h *Handler) ListDeletedJournals(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var fyID *uuid.UUID
	if s := q.Get("fy"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
			return
		}
		fyID = &id
	}
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))

	entries, total, err := h.listDeleted.Execute(r.Context(), journal.ListDeletedInput{
		TenantID: tenantID, FiscalYearID: fyID, Page: page, PerPage: perPage,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]any, len(entries))
	for i, e := range entries {
		out[i] = dto.ToJournalResponse(e)
	}
	response.OK(w, map[string]any{
		"items":    out,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

// ── Numbering Gaps & Compact ────────────────────────────────────

// GetNumberingGaps GET /accounting/fiscal-years/{id}/numbering-gaps
func (h *Handler) GetNumberingGaps(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	report, err := h.detectGaps.Execute(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}

// CompactNumbering POST /accounting/fiscal-years/{id}/compact-numbering
func (h *Handler) CompactNumbering(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	result, err := h.compactNums.Execute(r.Context(), tenantID, fyID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// RenumberByDateRange POST /accounting/fiscal-years/{id}/renumber-by-date
// شماره‌گذاری مجدد اسناد یک بازه‌ی تاریخی بر اساس تاریخ و ساعت،
// در محدوده‌ی شماره‌های خودشان.
func (h *Handler) RenumberByDateRange(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req renumberByDateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	from, err := time.Parse("2006-01-02", req.From)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	to, err := time.Parse("2006-01-02", req.To)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	result, err := h.compactNums.ExecuteDateRange(r.Context(), tenantID, fyID, userID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

type renumberByDateRequest struct {
	From string `json:"from"` // YYYY-MM-DD (میلادی)
	To   string `json:"to"`   // YYYY-MM-DD (میلادی)
}
