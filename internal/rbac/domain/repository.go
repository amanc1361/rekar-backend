package domain

import (
	"context"

	"github.com/google/uuid"
)

// RoleRepository مدیریت نقش‌ها
type RoleRepository interface {
	CreateRole(ctx context.Context, in *CreateRoleInput) (*Role, error)
	GetRoleByID(ctx context.Context, id, tenantID uuid.UUID) (*Role, error)
	GetSystemRoleByName(ctx context.Context, name string) (*Role, error)
	ListRoles(ctx context.Context, tenantID uuid.UUID) ([]*Role, error)
	UpdateRole(ctx context.Context, id, tenantID uuid.UUID, name, description string) (*Role, error)
	DeleteRole(ctx context.Context, id, tenantID uuid.UUID) error
	AssignPermissions(ctx context.Context, roleID uuid.UUID, permissionCodes []string) error
	GetRolePermissions(ctx context.Context, roleID uuid.UUID) ([]*Permission, error)
}

// MemberRoleRepository مدیریت نقش‌های اعضا
type MemberRoleRepository interface {
	AssignRolesToMember(ctx context.Context, tenantMemberID uuid.UUID, roleIDs []uuid.UUID) error
	GetMemberRoles(ctx context.Context, tenantMemberID uuid.UUID) ([]*Role, error)
	AssignSystemRoleByName(ctx context.Context, tenantMemberID uuid.UUID, roleName string) error

	// ── حفظ‌شده از مخزن ──
	// MemberInTenant — بررسی این‌که یک عضو (tenant_users.id) واقعاً متعلق به این شرکت است.
	// جلوگیری از دستکاری بین‌شرکتی (memberID یک شرکت روی شرکت دیگر).
	MemberInTenant(ctx context.Context, tenantMemberID, tenantID uuid.UUID) (bool, error)
}

// MemberPermissionOverride — یک permission روی کاربر سطح (granted=true یا false)
type MemberPermissionOverride struct {
	TenantMemberID uuid.UUID
	PermissionID   uuid.UUID
	PermissionCode string
	Granted        bool // true=grant (اضافه به roleهای کاربر)، false=deny (لغو)
}

// MemberPermissionRepository — دسترسی‌های مستقیم سطح عضو
type MemberPermissionRepository interface {
	// SetPermissionsForMember — replace همه custom permissions یک عضو
	SetPermissionsForMember(ctx context.Context, tenantMemberID uuid.UUID, overrides []MemberPermissionOverride) error

	// GetPermissionsForMember — overrides یک عضو
	GetPermissionsForMember(ctx context.Context, tenantMemberID uuid.UUID) ([]*MemberPermissionOverride, error)

	// GetEffectivePermissions — permission نهایی یک عضو:
	//   = (مجموع permissions نقش‌های اعضا) + (overrides با granted=true) − (overrides با granted=false)
	GetEffectivePermissions(ctx context.Context, tenantMemberID uuid.UUID) ([]string, error)

	// GetEffectivePermissionsForUser — برای یوزر فعلی (user_id + tenant_id) - برای /me endpoint
	GetEffectivePermissionsForUser(ctx context.Context, userID, tenantID uuid.UUID) ([]string, error)

	// GetPermissionMatrix — کل اطلاعات: همه کاربران × همه permissions
	GetPermissionMatrix(ctx context.Context, tenantID uuid.UUID) ([]*PermissionMatrixRow, error)
}

// PermissionMatrixRow — یک سطر از ماتریس
type PermissionMatrixRow struct {
	TenantMemberID uuid.UUID
	UserID         uuid.UUID
	UserName       string
	UserPhone      string
	Email          string
	IsOwner        bool
	Roles          []*Role
	EffectivePerms []string // codes
	DirectGrants   []string // codes (override granted=true)
	DirectDenies   []string // codes (override granted=false)
}

// PermissionRepository مدیریت permissions
type PermissionRepository interface {
	ListAll(ctx context.Context) ([]*Permission, error)
	ListByModule(ctx context.Context, moduleCode string) ([]*Permission, error)
	GetByCode(ctx context.Context, code string) (*Permission, error)
}
