package http

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

// CreateFloatingSub POST /accounting/floating-subs
func (h *Handler) CreateFloatingSub(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateFloatingSubRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	dimID, err := uuid.Parse(req.DimensionTypeID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DIMENSION_TYPE_ID", "شناسه‌ی نوع تفصیلی نامعتبر است", 400))
		return
	}

	in := &domain.CreateFloatingSubInput{
		TenantID: tenantID, DimensionTypeID: dimID,
		Code: req.Code, Name: req.Name, Description: req.Description,
		Metadata: req.Metadata,
	}
	created, err := h.subsCRUD.Create(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToFloatingSubResponse(created))
}

// UpdateFloatingSub PUT /accounting/floating-subs/:id
func (h *Handler) UpdateFloatingSub(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateFloatingSubRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateFloatingSubInput{
		Name: req.Name, Description: req.Description,
		IsActive: req.IsActive, Metadata: req.Metadata,
	}
	updated, err := h.subsCRUD.Update(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFloatingSubResponse(updated))
}

// DeleteFloatingSub DELETE /accounting/floating-subs/:id
func (h *Handler) DeleteFloatingSub(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	if err := h.subsCRUD.Delete(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ListFloatingSubs GET /accounting/floating-subs
func (h *Handler) ListFloatingSubs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage <= 0 {
		perPage = 50
	}

	var dimID uuid.UUID
	if v := q.Get("dimension_type_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			dimID = id
		}
	}

	results, total, err := h.subsCRUD.List(r.Context(), tenantID, dimID, page, perPage, q.Get("q"))
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]*dto.FloatingSubResponse, 0, len(results))
	for _, s := range results {
		out = append(out, dto.ToFloatingSubResponse(s))
	}
	response.OKWithMeta(w, out, response.NewMeta(page, perPage, total))
}

// ListDimensionTypes GET /accounting/dimension-types
func (h *Handler) ListDimensionTypes(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	results, err := h.subsCRUD.ListDimensionTypes(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.DimensionTypeResponse, 0, len(results))
	for _, d := range results {
		out = append(out, dto.ToDimensionTypeResponse(d))
	}
	response.OK(w, out)
}

// NextFloatingSubCode GET /accounting/floating-subs/next-code?dimension_type_id=...
// کد پیشنهادی بعدی برای تفصیلی جدید در یک نوع
func (h *Handler) NextFloatingSubCode(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	dimIDStr := r.URL.Query().Get("dimension_type_id")
	if dimIDStr == "" {
		response.Error(w, apperror.New("MISSING_DIMENSION_TYPE_ID", "dimension_type_id الزامی است", 400))
		return
	}
	dimID, err := uuid.Parse(dimIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DIMENSION_TYPE_ID", "dimension_type_id نامعتبر", 400))
		return
	}
	code, err := h.subRepo.NextSubCode(r.Context(), tenantID, dimID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
