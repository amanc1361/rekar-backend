package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/delivery/dto"
	rbacdomain "github.com/saas-accounting/backend/internal/rbac/domain"
	"github.com/saas-accounting/backend/internal/rbac/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	listRoles         *usecase.ListRolesUseCase
	createRole        *usecase.CreateRoleUseCase
	deleteRole        *usecase.DeleteRoleUseCase
	updateRole        *usecase.UpdateRoleUseCase
	getRole           *usecase.GetRoleUseCase
	assignPerms       *usecase.AssignPermissionsUseCase
	assignRoles       *usecase.AssignRolesToMemberUseCase
	getMemberRoles    *usecase.GetMemberRolesUseCase
	listPermissions   *usecase.ListPermissionsUseCase
	setMemberPerms    *usecase.SetMemberPermissionsUseCase
	getEffectivePerms *usecase.GetEffectivePermissionsUseCase
	getPermMatrix     *usecase.GetPermissionMatrixUseCase
	memberScope       rbacdomain.MemberRoleRepository // برای بررسی تعلق عضو به شرکت
	guard             *usecase.GrantGuard             // ضد افزایش دسترسی
}

// SetGrantGuard — قواعد ضد افزایش دسترسی (خود، مالک، فراتر از مجوزهای خود)
func (h *Handler) SetGrantGuard(g *usecase.GrantGuard) { h.guard = g }

func NewHandler(
	listRoles *usecase.ListRolesUseCase,
	createRole *usecase.CreateRoleUseCase,
	deleteRole *usecase.DeleteRoleUseCase,
	updateRole *usecase.UpdateRoleUseCase,
	getRole *usecase.GetRoleUseCase,
	assignPerms *usecase.AssignPermissionsUseCase,
	assignRoles *usecase.AssignRolesToMemberUseCase,
	getMemberRoles *usecase.GetMemberRolesUseCase,
	listPermissions *usecase.ListPermissionsUseCase,
	setMemberPerms *usecase.SetMemberPermissionsUseCase,
	getEffectivePerms *usecase.GetEffectivePermissionsUseCase,
	getPermMatrix *usecase.GetPermissionMatrixUseCase,
	memberScope rbacdomain.MemberRoleRepository,
) *Handler {
	return &Handler{
		listRoles: listRoles, createRole: createRole, deleteRole: deleteRole, updateRole: updateRole,
		getRole: getRole, assignPerms: assignPerms, assignRoles: assignRoles,
		getMemberRoles: getMemberRoles, listPermissions: listPermissions,
		setMemberPerms: setMemberPerms, getEffectivePerms: getEffectivePerms, getPermMatrix: getPermMatrix,
		memberScope: memberScope,
	}
}

// requireMemberInTenant — بررسی می‌کند memberID متعلق به شرکت جاری باشد.
// جلوی دستکاری بین‌شرکتی نقش/دسترسی را می‌گیرد. memberID را از URL و tenantID را از context می‌خواند.
func (h *Handler) requireMemberInTenant(r *http.Request, memberID uuid.UUID) error {
	tenantID := contextkey.TenantID(r.Context())
	ok, err := h.memberScope.MemberInTenant(r.Context(), memberID, tenantID)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.New("MEMBER_NOT_IN_TENANT", "این عضو متعلق به شرکت شما نیست", http.StatusNotFound)
	}
	return nil
}

// ListRoles GET /api/v1/tenants/{tenantID}/roles
func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.listRoles.Execute(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	res := make([]*dto.RoleResponse, len(list))
	for i, role := range list {
		res[i] = dto.ToRoleResponse(role)
	}
	response.OK(w, res)
}

// CreateRole POST /api/v1/tenants/{tenantID}/roles
func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateRoleRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	role, err := h.createRole.Execute(r.Context(), tenantID, usecase.CreateRoleInput{
		Name: req.Name, Description: req.Description,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToRoleResponse(role))
}

// GetRole GET /api/v1/tenants/{tenantID}/roles/{roleID}
func (h *Handler) GetRole(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	roleID, err := uuidParam(r, "roleID")
	if err != nil {
		response.Error(w, err)
		return
	}

	out, err := h.getRole.Execute(r.Context(), tenantID, roleID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToRoleDetailResponse(out.Role, out.Permissions))
}

// DeleteRole DELETE /api/v1/tenants/{tenantID}/roles/{roleID}
func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	roleID, err := uuidParam(r, "roleID")
	if err != nil {
		response.Error(w, err)
		return
	}

	if err := h.deleteRole.Execute(r.Context(), tenantID, roleID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// AssignPermissions PUT /api/v1/tenants/{tenantID}/roles/{roleID}/permissions
func (h *Handler) AssignPermissions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	roleID, err := uuidParam(r, "roleID")
	if err != nil {
		response.Error(w, err)
		return
	}

	var req dto.AssignPermissionsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if h.guard != nil {
		if err := h.guard.CheckCodes(r.Context(), req.PermissionCodes); err != nil {
			response.Error(w, err)
			return
		}
	}
	if err := h.assignPerms.Execute(r.Context(), tenantID, roleID, usecase.AssignPermissionsInput{
		PermissionCodes: req.PermissionCodes,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// AssignRolesToMember PUT /api/v1/tenants/{tenantID}/members/{memberID}/roles
func (h *Handler) AssignRolesToMember(w http.ResponseWriter, r *http.Request) {
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.requireMemberInTenant(r, memberID); err != nil {
		response.Error(w, err)
		return
	}

	var req dto.AssignRolesRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if h.guard != nil {
		tenantID := contextkey.TenantID(r.Context())
		if err := h.guard.CheckTarget(r.Context(), tenantID, memberID); err != nil {
			response.Error(w, err)
			return
		}
		if err := h.guard.CheckRoles(r.Context(), tenantID, req.RoleIDs); err != nil {
			response.Error(w, err)
			return
		}
	}
	if err := h.assignRoles.Execute(r.Context(), memberID, usecase.AssignRolesInput{
		RoleIDs: req.RoleIDs,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// GetMemberRoles GET /api/v1/tenants/{tenantID}/members/{memberID}/roles
func (h *Handler) GetMemberRoles(w http.ResponseWriter, r *http.Request) {
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}

	if err := h.requireMemberInTenant(r, memberID); err != nil {
		response.Error(w, err)
		return
	}

	out, err := h.getMemberRoles.Execute(r.Context(), memberID)
	if err != nil {
		response.Error(w, err)
		return
	}

	roles := make([]*dto.RoleResponse, len(out.Roles))
	for i, role := range out.Roles {
		roles[i] = dto.ToRoleResponse(role)
	}

	perms := make([]*dto.PermissionResponse, len(out.Permissions))
	for i, p := range out.Permissions {
		perms[i] = dto.ToPermissionResponse(p)
	}

	response.OK(w, dto.MemberRolesResponse{Roles: roles, Permissions: perms})
}

// ListPermissions GET /api/v1/permissions
func (h *Handler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	module := r.URL.Query().Get("module")
	list, err := h.listPermissions.Execute(r.Context(), module)
	if err != nil {
		response.Error(w, err)
		return
	}

	// مجوزهای پنل مدیریت پلتفرم (ADMIN) به شرکت‌ها نشان داده نمی‌شوند
	res := make([]*dto.PermissionResponse, 0, len(list))
	for _, p := range list {
		if p.ModuleCode == "ADMIN" {
			continue
		}
		res = append(res, dto.ToPermissionResponse(p))
	}
	response.OK(w, res)
}

// ── helpers ───────────────────────────────────────────────────────

func decode(r *http.Request, dst interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

// UpdateRole PUT /api/v1/tenants/{tenantID}/roles/{roleID}
func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	roleID, err := uuid.Parse(chi.URLParam(r, "roleID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON.Wrap(err))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	role, err := h.updateRole.Execute(r.Context(), tenantID, roleID, usecase.UpdateRoleInput{
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToRoleResponse(role))
}

// ── New: Member-Level Permissions & Matrix ──────────────────────

// GetMemberPermissions GET /api/v1/tenants/{tenantID}/members/{memberID}/permissions
// Returns direct overrides for the member
func (h *Handler) GetMemberPermissions(w http.ResponseWriter, r *http.Request) {
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.requireMemberInTenant(r, memberID); err != nil {
		response.Error(w, err)
		return
	}
	overrides, err := h.getEffectivePerms.GetOverrides(r.Context(), memberID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		PermissionCode string `json:"permission_code"`
		Granted        bool   `json:"granted"`
	}
	out := make([]item, 0, len(overrides))
	for _, o := range overrides {
		out = append(out, item{PermissionCode: o.PermissionCode, Granted: o.Granted})
	}
	response.OK(w, out)
}

// SetMemberPermissions PUT /api/v1/tenants/{tenantID}/members/{memberID}/permissions
func (h *Handler) SetMemberPermissions(w http.ResponseWriter, r *http.Request) {
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}

	if err := h.requireMemberInTenant(r, memberID); err != nil {
		response.Error(w, err)
		return
	}

	var req dto.SetMemberPermissionsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if h.guard != nil {
		if err := h.guard.CheckTarget(r.Context(), contextkey.TenantID(r.Context()), memberID); err != nil {
			response.Error(w, err)
			return
		}
		if err := h.guard.CheckCodes(r.Context(), req.Grants); err != nil {
			response.Error(w, err)
			return
		}
	}
	if err := h.setMemberPerms.Execute(r.Context(), &usecase.SetMemberPermissionsInput{
		TenantMemberID: memberID,
		Grants:         req.Grants,
		Denies:         req.Denies,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"ok": true})
}

// GetMemberEffectivePermissions GET /api/v1/tenants/{tenantID}/members/{memberID}/effective-permissions
func (h *Handler) GetMemberEffectivePermissions(w http.ResponseWriter, r *http.Request) {
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.requireMemberInTenant(r, memberID); err != nil {
		response.Error(w, err)
		return
	}
	perms, err := h.getEffectivePerms.ByMember(r.Context(), memberID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"permissions": perms})
}

// GetMyPermissions GET /api/v1/tenants/{tenantID}/my-permissions
// Permissions for the currently authenticated user in this tenant
func (h *Handler) GetMyPermissions(w http.ResponseWriter, r *http.Request) {
	userID := contextkey.UserID(r.Context())
	tenantID := contextkey.TenantID(r.Context())

	perms, err := h.getEffectivePerms.ByUser(r.Context(), userID, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"permissions": perms})
}

// GetPermissionMatrix GET /api/v1/tenants/{tenantID}/permission-matrix
func (h *Handler) GetPermissionMatrix(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	matrix, err := h.getPermMatrix.Execute(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type roleOut struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		IsSystem bool   `json:"is_system"`
	}
	type rowOut struct {
		TenantMemberID string    `json:"tenant_member_id"`
		UserID         string    `json:"user_id"`
		UserName       string    `json:"user_name"`
		UserPhone      string    `json:"user_phone"`
		Email          string    `json:"email"`
		IsOwner        bool      `json:"is_owner"`
		Roles          []roleOut `json:"roles"`
		EffectivePerms []string  `json:"effective_permissions"`
		DirectGrants   []string  `json:"direct_grants"`
		DirectDenies   []string  `json:"direct_denies"`
	}
	out := make([]rowOut, 0, len(matrix))
	for _, row := range matrix {
		roles := make([]roleOut, 0, len(row.Roles))
		for _, r := range row.Roles {
			roles = append(roles, roleOut{ID: r.ID.String(), Name: r.Name, IsSystem: r.IsSystem})
		}
		out = append(out, rowOut{
			TenantMemberID: row.TenantMemberID.String(),
			UserID:         row.UserID.String(),
			UserName:       row.UserName,
			UserPhone:      row.UserPhone,
			Email:          row.Email,
			IsOwner:        row.IsOwner,
			Roles:          roles,
			EffectivePerms: row.EffectivePerms,
			DirectGrants:   row.DirectGrants,
			DirectDenies:   row.DirectDenies,
		})
	}
	response.OK(w, out)
}
