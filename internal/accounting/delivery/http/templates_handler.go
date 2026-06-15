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

// CreateTemplate POST /accounting/templates
func (h *Handler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateTemplateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := buildTemplateInput(&req, tenantID)
	created, err := h.templatesCRUD.Create(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToTemplateResponse(created))
}

// ListTemplates GET /accounting/templates
func (h *Handler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	activeOnly, _ := strconv.ParseBool(r.URL.Query().Get("active_only"))
	results, err := h.templatesCRUD.List(r.Context(), tenantID, activeOnly)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.EntryTemplateResponse, 0, len(results))
	for _, t := range results {
		out = append(out, dto.ToTemplateResponse(t))
	}
	response.OK(w, out)
}

// GetTemplate GET /accounting/templates/:id
func (h *Handler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	t, err := h.templatesCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTemplateResponse(t))
}

// UpdateTemplate PUT /accounting/templates/:id
func (h *Handler) UpdateTemplate(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateTemplateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := buildTemplateInput(&req, tenantID)
	updated, err := h.templatesCRUD.Update(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTemplateResponse(updated))
}

// DeleteTemplate DELETE /accounting/templates/:id
func (h *Handler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.templatesCRUD.Delete(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ExpandTemplate POST /accounting/templates/:id/expand
func (h *Handler) ExpandTemplate(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.ExpandTemplateRequest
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
	entryDate, err := time.Parse("2006-01-02", req.EntryDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ سند نامعتبر است", 400))
		return
	}

	if req.VariableValues == nil {
		req.VariableValues = map[string]string{}
	}

	created, err := h.expandTemplate.Execute(r.Context(), tenantID, &domain.ExpandTemplateInput{
		TemplateID:     id,
		FiscalYearID:   fyID,
		EntryDate:      entryDate,
		Description:    req.Description,
		VariableValues: req.VariableValues,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.Created(w, dto.ToJournalResponse(created))
}

func buildTemplateInput(req *dto.CreateTemplateRequest, tenantID uuid.UUID) *domain.CreateTemplateInput {
	lines := make([]domain.TemplateLine, 0, len(req.TemplateData))
	for _, l := range req.TemplateData {
		dims := make([]domain.TemplateDimension, 0, len(l.DimensionDefaults))
		for _, d := range l.DimensionDefaults {
			dims = append(dims, domain.TemplateDimension{
				DimensionTypeCode: d.DimensionTypeCode,
				FloatingSubCode:   d.FloatingSubCode,
			})
		}
		lines = append(lines, domain.TemplateLine{
			AccountCode:       l.AccountCode,
			Side:              l.Side,
			AmountExpr:        l.AmountExpr,
			DescriptionExpr:   l.DescriptionExpr,
			DimensionDefaults: dims,
		})
	}

	vars := make([]domain.TemplateVariable, 0, len(req.Variables))
	for _, v := range req.Variables {
		vars = append(vars, domain.TemplateVariable{
			Key: v.Key, Label: v.Label, Type: v.Type,
			Required: v.Required, Default: v.Default,
		})
	}

	return &domain.CreateTemplateInput{
		TenantID:     tenantID,
		Name:         req.Name,
		Description:  req.Description,
		TemplateData: lines,
		Variables:    vars,
	}
}
