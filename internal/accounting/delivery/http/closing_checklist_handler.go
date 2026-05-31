package http

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ── Checklist ────────────────────────────────────────────────────

// GetClosingChecklist GET /accounting/fiscal-years/{id}/closing-checklist
// چک‌لیست پیش‌نیازهای بستن سال مالی
func (h *Handler) GetClosingChecklist(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	result, err := h.closingEngine.RunChecklist(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, checklistToResponse(result))
}

type checklistItemResponse struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Passed      bool   `json:"passed"`
	ActionLabel string `json:"action_label,omitempty"`
	ActionURL   string `json:"action_url,omitempty"`
}

type checklistResponse struct {
	Items     []checklistItemResponse `json:"items"`
	CanStart  bool                    `json:"can_start"`
	HasIssues bool                    `json:"has_issues"`
}

func checklistToResponse(r *closing.ChecklistResult) *checklistResponse {
	if r == nil {
		return &checklistResponse{}
	}
	out := &checklistResponse{
		Items:     make([]checklistItemResponse, len(r.Items)),
		CanStart:  r.CanStart,
		HasIssues: r.HasIssues,
	}
	for i, it := range r.Items {
		out.Items[i] = checklistItemResponse{
			Code:        it.Code,
			Title:       it.Title,
			Description: it.Description,
			Severity:    string(it.Severity),
			Passed:      it.Passed,
			ActionLabel: it.ActionLabel,
			ActionURL:   it.ActionURL,
		}
	}
	return out
}

// ── Reopen ────────────────────────────────────────────────────

// ReopenFiscalYearFull POST /accounting/fiscal-years/{id}/reopen-full
// بازکردن کامل سال مالی با حذف زنجیره‌ای سندهای سیستمی
func (h *Handler) ReopenFiscalYearFull(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	result, err := h.closingEngine.ReopenFiscalYear(r.Context(), tenantID, fyID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, reopenToResponse(result))
}

type reopenResponse struct {
	DeletedEntries []string `json:"deleted_entries"`
	FyStatusBefore string   `json:"fy_status_before"`
	FyStatusAfter  string   `json:"fy_status_after"`
	NextFyAffected string   `json:"next_fy_affected,omitempty"`
}

func reopenToResponse(r *closing.ReopenResult) *reopenResponse {
	if r == nil {
		return &reopenResponse{}
	}
	out := &reopenResponse{
		DeletedEntries: r.DeletedEntries,
		FyStatusBefore: r.FyStatusBefore,
		FyStatusAfter:  r.FyStatusAfter,
	}
	if r.NextFyAffected != nil {
		out.NextFyAffected = r.NextFyAffected.String()
	}
	return out
}
