package http

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/ticketing/delivery/dto"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/pkg/validator"
)

// activeOnly — فهرست‌های تنظیمات به‌صورت پیش‌فرض فقط موارد فعال را می‌دهند،
// مگر اینکه صفحه‌ی تنظیمات صریحاً همه را بخواهد (?all=true).
func activeOnly(r *http.Request) bool { return r.URL.Query().Get("all") != "true" }

func boolOrTrue(p *bool) bool {
	if p == nil {
		return true
	}
	return *p
}

// ── واحدها ───────────────────────────────────────────────────────

func (h *Handler) ListDepartments(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settings.ListDepartments(r.Context(), tenantID, activeOnly(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepartmentResponse, 0, len(items))
	for i := range items {
		out = append(out, dto.ToDepartmentResponse(&items[i]))
	}
	response.OK(w, out)
}

func (h *Handler) CreateDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.DepartmentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	d, err := h.settings.CreateDepartment(r.Context(), &domain.Department{
		TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		LeadUserID: req.LeadUserID, SortOrder: req.SortOrder, IsActive: boolOrTrue(req.IsActive),
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToDepartmentResponse(d))
}

func (h *Handler) UpdateDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.DepartmentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.settings.UpdateDepartment(r.Context(), &domain.Department{
		ID: id, TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		LeadUserID: req.LeadUserID, SortOrder: req.SortOrder, IsActive: boolOrTrue(req.IsActive),
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDepartmentResponse(d))
}

func (h *Handler) DeleteDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.settings.DeleteDepartment(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ListDepartmentMembers(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settings.ListDepartmentMembers(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepartmentMemberResponse, 0, len(items))
	for _, m := range items {
		out = append(out, dto.DepartmentMemberResponse{UserID: m.UserID, UserName: m.UserName})
	}
	response.OK(w, out)
}

func (h *Handler) AddDepartmentMember(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ParticipantRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	if err := h.settings.AddDepartmentMember(r.Context(), tenantID, id, req.UserID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"added": true})
}

func (h *Handler) RemoveDepartmentMember(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID, err := uuidParam(r, "userId")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.settings.RemoveDepartmentMember(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── دسته‌ها ──────────────────────────────────────────────────────

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settings.ListCategories(r.Context(), tenantID, activeOnly(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.CategoryResponse, 0, len(items))
	for i := range items {
		out = append(out, dto.ToCategoryResponse(&items[i]))
	}
	response.OK(w, out)
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CategoryRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	c, err := h.settings.CreateCategory(r.Context(), &domain.Category{
		TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		DepartmentID: req.DepartmentID, SortOrder: req.SortOrder, IsActive: boolOrTrue(req.IsActive),
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCategoryResponse(c))
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CategoryRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.settings.UpdateCategory(r.Context(), &domain.Category{
		ID: id, TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		DepartmentID: req.DepartmentID, SortOrder: req.SortOrder, IsActive: boolOrTrue(req.IsActive),
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCategoryResponse(c))
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.settings.DeleteCategory(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── SLA ──────────────────────────────────────────────────────────

func (h *Handler) ListSLA(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settings.ListSLA(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.SLAResponse, 0, len(items))
	for i := range items {
		out = append(out, dto.ToSLAResponse(&items[i]))
	}
	response.OK(w, out)
}

func slaFromRequest(req dto.SLARequest) *domain.SLAPolicy {
	p := &domain.SLAPolicy{
		Name: req.Name, CategoryID: req.CategoryID,
		FirstResponseMins: req.FirstResponseMins, ResolutionMins: req.ResolutionMins,
		IsActive: boolOrTrue(req.IsActive),
	}
	if req.Priority != nil && *req.Priority != "" {
		prio := domain.Priority(*req.Priority)
		p.Priority = &prio
	}
	return p
}

func (h *Handler) CreateSLA(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.SLARequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	p := slaFromRequest(req)
	p.TenantID = tenantID
	created, err := h.settings.CreateSLA(r.Context(), p)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSLAResponse(created))
}

func (h *Handler) UpdateSLA(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.SLARequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	p := slaFromRequest(req)
	p.ID, p.TenantID = id, tenantID
	updated, err := h.settings.UpdateSLA(r.Context(), p)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSLAResponse(updated))
}

func (h *Handler) DeleteSLA(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.settings.DeleteSLA(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}
