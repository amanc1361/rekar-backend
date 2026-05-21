package dto

import "github.com/google/uuid"

type CreateRoleRequest struct {
	Name        string `json:"name"        validate:"required,min=2,max=100"`
	Description string `json:"description" validate:"omitempty,max=255"`
}

type AssignPermissionsRequest struct {
	PermissionCodes []string `json:"permission_codes" validate:"required"`
}

type AssignRolesRequest struct {
	RoleIDs []uuid.UUID `json:"role_ids" validate:"required"`
}

// UpdateRoleRequest
type UpdateRoleRequest struct {
	Name        string `json:"name"        validate:"required,min=2,max=100"`
	Description string `json:"description" validate:"omitempty,max=500"`
}

// ── Member-level permissions ─────────────────────────────────

// SetMemberPermissionsRequest — تنظیم permission override های یک عضو
type SetMemberPermissionsRequest struct {
	Grants []string `json:"grants" validate:"dive,min=1,max=100"`
	Denies []string `json:"denies" validate:"dive,min=1,max=100"`
}
