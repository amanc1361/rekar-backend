package contextkey

import (
	"context"

	"github.com/google/uuid"
)

type key string

const (
	userIDKey       key = "user_id"
	tenantIDKey     key = "tenant_id"
	tenantUserIDKey key = "tenant_user_id"
	fiscalYearIDKey key = "fiscal_year_id"
	isOwnerKey      key = "is_owner"
	modulesKey      key = "active_modules"
	permissionsKey  key = "user_permissions"
)

// ── Setters ───────────────────────────────────────────────────────

func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func WithTenantID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, tenantIDKey, id)
}

func WithTenantUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, tenantUserIDKey, id)
}

func WithFiscalYearID(ctx context.Context, id *uuid.UUID) context.Context {
	return context.WithValue(ctx, fiscalYearIDKey, id)
}

func WithIsOwner(ctx context.Context, isOwner bool) context.Context {
	return context.WithValue(ctx, isOwnerKey, isOwner)
}

func WithActiveModules(ctx context.Context, modules []string) context.Context {
	return context.WithValue(ctx, modulesKey, modules)
}

func WithPermissions(ctx context.Context, permissions []string) context.Context {
	return context.WithValue(ctx, permissionsKey, permissions)
}

// ── Getters ───────────────────────────────────────────────────────

func UserID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(userIDKey).(uuid.UUID)
	return v
}

func TenantID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(tenantIDKey).(uuid.UUID)
	return v
}

func TenantUserID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(tenantUserIDKey).(uuid.UUID)
	return v
}

func FiscalYearID(ctx context.Context) *uuid.UUID {
	v, _ := ctx.Value(fiscalYearIDKey).(*uuid.UUID)
	return v
}

func IsOwner(ctx context.Context) bool {
	v, _ := ctx.Value(isOwnerKey).(bool)
	return v
}

func ActiveModules(ctx context.Context) []string {
	v, _ := ctx.Value(modulesKey).([]string)
	return v
}

func HasModule(ctx context.Context, code string) bool {
	for _, m := range ActiveModules(ctx) {
		if m == code {
			return true
		}
	}
	return false
}

func Permissions(ctx context.Context) []string {
	v, _ := ctx.Value(permissionsKey).([]string)
	return v
}

func HasPermission(ctx context.Context, code string) bool {
	for _, p := range Permissions(ctx) {
		if p == code {
			return true
		}
	}
	return false
}
