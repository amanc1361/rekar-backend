package http

import (
	"net/http"
	"strconv"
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

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))

	var status *domain.ProjectStatus
	if s := q.Get("status"); s != "" {
		st := domain.ProjectStatus(s)
		status = &st
	}

	projects, total, err := h.projectCRUD.List(r.Context(), tenantID, status, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}

	items := make([]*dto.ProjectResponse, len(projects))
	for i, p := range projects {
		items[i] = dto.ToProjectResponse(p)
	}
	response.OK(w, map[string]any{
		"items": items, "total": total,
		"page": page, "per_page": perPage,
	})
}

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	p, err := h.projectCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProjectResponse(p))
}

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateProjectRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	in, err := req.ToDomain(tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	p, err := h.projectCRUD.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProjectResponse(p))
}

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateProjectRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	p, err := h.projectCRUD.Update(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProjectResponse(p))
}

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.projectCRUD.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Cost Center Handlers
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCostCenters(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var centerType *domain.CostCenterType
	if s := q.Get("center_type"); s != "" {
		ct := domain.CostCenterType(s)
		centerType = &ct
	}

	ccs, err := h.costCenterCRUD.List(r.Context(), tenantID, centerType)
	if err != nil {
		response.Error(w, err)
		return
	}

	items := make([]*dto.CostCenterResponse, len(ccs))
	for i, c := range ccs {
		items[i] = dto.ToCostCenterResponse(c)
	}
	response.OK(w, items)
}

func (h *Handler) GetCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	c, err := h.costCenterCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCostCenterResponse(c))
}

func (h *Handler) CreateCostCenter(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateCostCenterRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	c, err := h.costCenterCRUD.Create(r.Context(), req.ToDomain(tenantID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCostCenterResponse(c))
}

func (h *Handler) UpdateCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateCostCenterRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	c, err := h.costCenterCRUD.Update(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCostCenterResponse(c))
}

func (h *Handler) DeleteCostCenter(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.costCenterCRUD.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Dimensional P&L Report
// ════════════════════════════════════════════════════════════════

func (h *Handler) DimensionalPnLReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	dimTypeID, err := uuid.Parse(q.Get("dimension_type_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DIM", "شناسه‌ی نوع تفصیلی نامعتبر است", 400))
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
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		DimensionTypeID: dimTypeID,
		FromDate:        from,
		ToDate:          to,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}
