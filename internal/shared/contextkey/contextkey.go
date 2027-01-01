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
	disabledFeatKey key = "disabled_features"
	permissionsKey  key = "user_permissions"
	// Phase 4: visitor portal
	agentIDKey   key = "visitor_agent_id"
	isVisitorKey key = "is_visitor"
	jtiKey       key = "session_jti"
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

// ── Phase 4: Visitor Portal ───────────────────────────────────────

func WithVisitorAgentID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, agentIDKey, id)
}

func WithIsVisitor(ctx context.Context, v bool) context.Context {
	return context.WithValue(ctx, isVisitorKey, v)
}

func WithSessionJTI(ctx context.Context, jti string) context.Context {
	return context.WithValue(ctx, jtiKey, jti)
}

// VisitorAgentID — agent_id از token visitor (یا nil UUID اگر visitor نیست)
func VisitorAgentID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(agentIDKey).(uuid.UUID)
	return v
}

// IsVisitor — آیا درخواست از طریق visitor portal آمده؟
func IsVisitor(ctx context.Context) bool {
	v, _ := ctx.Value(isVisitorKey).(bool)
	return v
}

// SessionJTI — برای logout
func SessionJTI(ctx context.Context) string {
	v, _ := ctx.Value(jtiKey).(string)
	return v
}

// ─── Phase 5 (Storefront/POS): Cashier ─────────────────────────────

const (
	cashierIDKey       key = "cashier_id"
	cashierTenantIDKey key = "cashier_tenant_id"
	isCashierKey       key = "is_cashier"
)

func WithCashierID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, cashierIDKey, id)
}
func WithCashierTenantID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, cashierTenantIDKey, id)
}
func WithIsCashier(ctx context.Context, v bool) context.Context {
	return context.WithValue(ctx, isCashierKey, v)
}

// CashierID — id صندوقدار اگر از طریق POS token آمده
func CashierID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(cashierIDKey).(uuid.UUID)
	return v
}

// CashierTenantID — tenant id که در CashierToken بود
func CashierTenantID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(cashierTenantIDKey).(uuid.UUID)
	return v
}

// IsCashier — آیا درخواست از POS terminal آمده؟
func IsCashier(ctx context.Context) bool {
	v, _ := ctx.Value(isCashierKey).(bool)
	return v
}

// WithDisabledFeatures — زیرمجموعه‌های خاموش شرکت (سراسری، پلن یا تنظیم دستی ادمین)
func WithDisabledFeatures(ctx context.Context, codes []string) context.Context {
	m := make(map[string]bool, len(codes))
	for _, c := range codes {
		m[c] = true
	}
	return context.WithValue(ctx, disabledFeatKey, m)
}

// FeatureEnabled — زیرمجموعه برای این شرکت روشن است؟ (نبودن در فهرست خاموش‌ها = روشن)
func FeatureEnabled(ctx context.Context, code string) bool {
	m, _ := ctx.Value(disabledFeatKey).(map[string]bool)
	return !m[code]
}

// ─── جلسه‌ی پشتیبانی پلتفرم ─────────────────────────────────────
// وقتی درخواست با توکن پشتیبانی آمده، هویت واقعی (ادمین) و حالت
// جلسه اینجا نگه داشته می‌شود تا لاگ داخل شرکت به نام پشتیبانی
// ثبت شود، نه مشتری. UserID همچنان کاربر هدف است (عضویت شرکت و
// مجوزها از او خوانده می‌شود).

const (
	supportActorKey   key = "support_actor_id"
	supportSessionKey key = "support_session_id"
	supportModeKey    key = "support_mode"
)

func WithSupport(ctx context.Context, actorID, sessionID uuid.UUID, mode string) context.Context {
	ctx = context.WithValue(ctx, supportActorKey, actorID)
	ctx = context.WithValue(ctx, supportSessionKey, sessionID)
	return context.WithValue(ctx, supportModeKey, mode)
}

// SupportActorID — ادمین پشتیبانی؛ Nil یعنی درخواست پشتیبانی نیست.
func SupportActorID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(supportActorKey).(uuid.UUID)
	return v
}

func SupportSessionID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(supportSessionKey).(uuid.UUID)
	return v
}

func SupportMode(ctx context.Context) string {
	v, _ := ctx.Value(supportModeKey).(string)
	return v
}

func IsSupport(ctx context.Context) bool { return SupportActorID(ctx) != uuid.Nil }
