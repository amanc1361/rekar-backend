package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ── List ─────────────────────────────────────────────────────────

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	fyParam := r.URL.Query().Get("fy")
	if fyParam == "" {
		response.Error(w, apperror.New("MISSING_FY", "fy الزامی است", 400))
		return
	}
	fyID, err := uuid.Parse(fyParam)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fy نامعتبر", 400))
		return
	}

	items, err := h.budgetCRUD.List(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.AccountBudgetResponse, len(items))
	for i, b := range items {
		out[i] = dto.ToBudgetResponse(b)
	}
	response.OK(w, out)
}

// ── Upsert ───────────────────────────────────────────────────────

func (h *Handler) UpsertBudget(w http.ResponseWriter, r *http.Request) {
	var req dto.UpsertBudgetRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده‌های نامعتبر: "+err.Error(), 400))
		return
	}

	b, err := h.budgetCRUD.Upsert(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBudgetResponse(b))
}

// ── Get ──────────────────────────────────────────────────────────

func (h *Handler) GetBudget(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	b, err := h.budgetCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBudgetResponse(b))
}

// ── Delete ───────────────────────────────────────────────────────

func (h *Handler) DeleteBudget(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.budgetCRUD.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ── Variance Report ──────────────────────────────────────────────

func (h *Handler) VarianceReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fiscal_year_id نامعتبر", 400))
		return
	}

	asOf := time.Now()
	if s := q.Get("as_of"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "as_of نامعتبر", 400))
			return
		}
		asOf = t
	}

	var accType *domain.AccountType
	if s := q.Get("account_type"); s != "" {
		t := domain.AccountType(s)
		accType = &t
	}

	report, err := h.budgetCRUD.VarianceReport(r.Context(), budget.VarianceInput{
		TenantID: tenantID, FiscalYearID: fyID, AsOfDate: asOf, AccountType: accType,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToVarianceReportResponse(report))
}
