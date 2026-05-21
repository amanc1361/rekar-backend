package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type RoleResponse struct {
	ID          uuid.UUID  `json:"id"`
	TenantID    *uuid.UUID `json:"tenant_id,omitempty"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	IsSystem    bool       `json:"is_system"`
	CreatedAt   time.Time  `json:"created_at"`
}

type RoleDetailResponse struct {
	*RoleResponse
	Permissions []*PermissionResponse `json:"permissions"`
}

type PermissionResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	ModuleCode  string    `json:"module_code"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
}

type MemberRolesResponse struct {
	Roles       []*RoleResponse       `json:"roles"`
	Permissions []*PermissionResponse `json:"permissions"`
}

// ── Converters ────────────────────────────────────────────────────

func ToRoleResponse(r *domain.Role) *RoleResponse {
	return &RoleResponse{
		ID: r.ID, TenantID: r.TenantID,
		Name: r.Name, Description: r.Description,
		IsSystem: r.IsSystem, CreatedAt: r.CreatedAt,
	}
}

func ToPermissionResponse(p *domain.Permission) *PermissionResponse {
	return &PermissionResponse{
		ID: p.ID, Code: p.Code, ModuleCode: p.ModuleCode,
		Resource: p.Resource, Action: p.Action, Description: p.Description,
	}
}

func ToRoleDetailResponse(r *domain.Role, perms []*domain.Permission) *RoleDetailResponse {
	pr := make([]*PermissionResponse, len(perms))
	for i, p := range perms {
		pr[i] = ToPermissionResponse(p)
	}
	return &RoleDetailResponse{RoleResponse: ToRoleResponse(r), Permissions: pr}
}
