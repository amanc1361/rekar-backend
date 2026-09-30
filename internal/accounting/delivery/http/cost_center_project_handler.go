package http

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/reports"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ════════════════════════════════════════════════════════════════
// Project Handlers
// ════════════════════════════════════════════════════════════════

// ════════════════════════════════════════════════════════════════
// Cost Center Handlers
func (h *Handler) ListCostCenters(w http.ResponseWriter, r *http.Request) {
	var ct *domain.CostCenterType
	if v := r.URL.Query().Get("center_type"); v != "" {
		t := domain.CostCenterType(v)
		ct = &t
	}
	ccs, err := h.costCenterCRUD.List(r.Context(), contextkey.TenantID(r.Context()), ct)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CostCenterResponse, 0, len(ccs))
	for _, c := range ccs {
		out = append(out, dto.ToCostCenterResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) GetCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	c, err := h.costCenterCRUD.Get(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCostCenterResponse(c))
}

// CreateCostCenter — مرکز و تفصیلی نوع‌دارش (غیرتولیدی ۳۱، تولیدی ۳۲، خدماتی ۳۳)
func (h *Handler) CreateCostCenter(w http.ResponseWriter, r *http.Request) {
	var req dto.CostCenterRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.costCenterCRUD.Create(r.Context(), contextkey.TenantID(r.Context()), req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCostCenterResponse(c))
}

func (h *Handler) UpdateCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req dto.CostCenterRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.costCenterCRUD.Update(r.Context(), contextkey.TenantID(r.Context()), id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCostCenterResponse(c))
}

func (h *Handler) DeleteCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.costCenterCRUD.Delete(r.Context(), contextkey.TenantID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) DimensionalPnLReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	// سود و زیان به تفکیک تفصیلی‌های یک نوع (مثلاً مراکز هزینه ۳۱/۳۲/۳۳) — نوع الزامی است
	tafsiliType, err := parseTafsiliType(r)
	if err != nil || tafsiliType == nil {
		response.Error(w, apperror.New("INVALID_TAFSILI_TYPE", "نوع تفصیلی را مشخص کنید", 400))
		return
	}

	from, err := time.Parse("2006-01-02", q.Get("from_date"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	to, err := time.Parse("2006-01-02", q.Get("to_date"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}

	report, err := h.dimPnL.Execute(r.Context(), reports.DimensionPnLInput{
		TenantID:     tenantID,
		FiscalYearID: fyID,
		TafsiliType:  *tafsiliType,
		FromDate:     from,
		ToDate:       to,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}
