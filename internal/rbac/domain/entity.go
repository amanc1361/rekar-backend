package domain

import (
	"time"

	"github.com/google/uuid"
)

// Role نقش — می‌تواند system-wide (tenant_id=nil) یا tenant-specific باشد
type Role struct {
	ID          uuid.UUID
	TenantID    *uuid.UUID // nil = نقش سیستمی
	Name        string
	Description string
	IsSystem    bool
	CreatedAt   time.Time
}

func (r *Role) IsGlobal() bool  { return r.TenantID == nil }
func (r *Role) CanModify() bool { return !r.IsSystem }

// Permission یک دسترسی اتمیک در سیستم
type Permission struct {
	ID          uuid.UUID
	Code        string // مثال: "acc:journal:create"
	ModuleCode  string // مثال: "ACC"
	Resource    string // مثال: "journal"
	Action      string // مثال: "create"
	Description string
}

// MemberRole رابطه عضو-نقش
type MemberRole struct {
	TenantMemberID uuid.UUID
	RoleID         uuid.UUID
	AssignedAt     time.Time
}

// ── Input types ───────────────────────────────────────────────────

type CreateRoleInput struct {
	TenantID    uuid.UUID
	Name        string
	Description string
}
