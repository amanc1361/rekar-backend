package domain

import (
	"time"

	"github.com/google/uuid"
)

type PlatformAdmin struct {
	ID           uuid.UUID
	Username     string
	PasswordHash string
	FullName     string
	IsActive     bool
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type ContactStatus string

const (
	ContactNew      ContactStatus = "new"
	ContactRead     ContactStatus = "read"
	ContactReplied  ContactStatus = "replied"
	ContactArchived ContactStatus = "archived"
)

type ContactMessage struct {
	ID        uuid.UUID
	Name      string
	Email     string
	Phone     string
	Subject   string
	Message   string
	Status    ContactStatus
	AdminNote string
	IPAddress string
	UserAgent string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type DashboardStats struct {
	TotalUsers          int64 `json:"total_users"`
	VerifiedUsers       int64 `json:"verified_users"`
	TotalTenants        int64 `json:"total_tenants"`
	ActiveSubscriptions int64 `json:"active_subscriptions"`
	TotalRevenue        int64 `json:"total_revenue"`
	NewContactMessages  int64 `json:"new_contact_messages"`
	UsersThisMonth      int64 `json:"users_this_month"`
	RevenueThisMonth    int64 `json:"revenue_this_month"`
	// آمار اشتراک به تفکیک وضعیت
	TrialSubscriptions   int64 `json:"trial_subscriptions"`
	ExpiredSubscriptions int64 `json:"expired_subscriptions"`
	// اشتراک‌های رو به انقضا (۷ روز آینده) — برای پیگیری تمدید
	ExpiringSoon int64 `json:"expiring_soon"`
	// شرکت‌های تازه این ماه
	TenantsThisMonth int64 `json:"tenants_this_month"`
	// روند درآمد ماهانه (۶ ماه اخیر) برای نمودار
	RevenueTrend []MonthlyRevenue `json:"revenue_trend"`
}

// MonthlyRevenue — درآمد یک ماه برای نمودار روند
type MonthlyRevenue struct {
	Month   string `json:"month"`   // مثلاً "2026-06"
	Revenue int64  `json:"revenue"` // مجموع پرداخت‌های آن ماه (ریال)
}

type UserListItem struct {
	ID          uuid.UUID  `json:"id"`
	FullName    string     `json:"full_name"`
	Phone       string     `json:"phone"`
	Email       string     `json:"email"`
	IsVerified  bool       `json:"is_verified"`
	IsActive    bool       `json:"is_active"`
	TenantCount int        `json:"tenant_count"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type SubscriptionListItem struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	TenantName string     `json:"tenant_name"`
	PlanName   string     `json:"plan_name"`
	Status     string     `json:"status"`
	Amount     int64      `json:"amount"`
	StartsAt   *time.Time `json:"starts_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Module — ماژول قابل فروش (از جدول modules)
type Module struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	IsActive    bool   `json:"is_active"`
	IsSellable  bool   `json:"is_sellable"` // فروختنی؛ غیرفروختنی = ماژول پایه‌ی رایگان (همیشه روشن مگر تنظیم دستی)

	// ── حفظ‌شده از مخزن ──
}

// ModuleFeature — زیرمجموعه‌ی یک ماژول (کاتالوگ سراسری)
type ModuleFeature struct {
	ID          uuid.UUID `json:"id"`
	ModuleCode  string    `json:"module_code"`
	FeatureCode string    `json:"feature_code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sort_order"`
	IsActive    bool      `json:"is_active"`

	// ── حفظ‌شده از مخزن ──
}

// TenantModuleOverride — بازنویسی نمایش یک ماژول/زیرمجموعه برای یک شرکت خاص
type TenantModuleOverride struct {
	ID          uuid.UUID `json:"id"`
	TenantID    uuid.UUID `json:"tenant_id"`
	ModuleCode  string    `json:"module_code"`
	FeatureCode string    `json:"feature_code"` // خالی = کل ماژول
	IsEnabled   bool      `json:"is_enabled"`
	Note        string    `json:"note"`
}

// EffectiveFeature — وضعیت نهایی یک زیرمجموعه برای یک شرکت
type EffectiveFeature struct {
	FeatureCode string `json:"feature_code"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Source      string `json:"source"` // "plan" | "override" | "default_off"
}

// EffectiveModule — وضعیت نهایی یک ماژول و زیرمجموعه‌هایش برای یک شرکت
type EffectiveModule struct {
	Code     string             `json:"code"`
	Name     string             `json:"name"`
	Enabled  bool               `json:"enabled"`
	Source   string             `json:"source"` // "plan" | "override" | "default_off"
	Features []EffectiveFeature `json:"features"`
}

// PlanItem — پلن اشتراک برای نمایش/ویرایش در پنل ادمین
type PlanItem struct {
	ID              uuid.UUID      `json:"id"`
	Code            string         `json:"code"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	DurationDays    int            `json:"duration_days"`
	PriceIRR        int64          `json:"price_irr"`
	DiscountPercent float64        `json:"discount_percent"`
	FinalPrice      int64          `json:"final_price"` // قیمت پس از تخفیف (محاسبه‌شده)
	IsActive        bool           `json:"is_active"`
	Modules         []string       `json:"modules"`  // کدهای ماژول
	Features        []string       `json:"features"` // کدهای زیرمجموعه‌ی شامل پلن (خالی = همه‌ی زیرمجموعه‌های ماژول‌های پلن)
	MaxUsers        int            `json:"max_users"`
	Limits          map[string]any `json:"limits"` // سایر محدودیت‌ها
	DisplayOrder    int            `json:"display_order"`
	CreatedAt       time.Time      `json:"created_at"`
}

// TenantListFilter — server-side controls for the platform company directory.
type TenantListFilter struct {
	Search  string
	Status  string // empty = all; active or suspended
	Sort    string // newest (default), oldest or name
	Page    int
	PerPage int
}

// TenantListItem — یک شرکت در فهرست مدیریت شرکت‌ها
type TenantListItem struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Subdomain  string     `json:"subdomain"`
	OwnerName  string     `json:"owner_name"`
	OwnerPhone string     `json:"owner_phone"`
	IsActive   bool       `json:"is_active"`
	UserCount  int64      `json:"user_count"`
	PlanName   string     `json:"plan_name"`
	SubStatus  string     `json:"sub_status"`
	ExpiresAt  *time.Time `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// TenantDetail — جزئیات کامل یک شرکت
type TenantDetail struct {
	ID         uuid.UUID  `json:"id"`
	OwnerID    uuid.UUID  `json:"owner_id"`
	Name       string     `json:"name"`
	LegalName  string     `json:"legal_name"`
	NationalID string     `json:"national_id"`
	TaxID      string     `json:"tax_id"`
	Subdomain  string     `json:"subdomain"`
	IsActive   bool       `json:"is_active"`
	OwnerName  string     `json:"owner_name"`
	OwnerPhone string     `json:"owner_phone"`
	OwnerEmail string     `json:"owner_email"`
	UserCount  int64      `json:"user_count"`
	PlanName   string     `json:"plan_name"`
	SubStatus  string     `json:"sub_status"`
	ExpiresAt  *time.Time `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	// آمار استفاده
	InvoiceCount  int64 `json:"invoice_count"`
	ProductCount  int64 `json:"product_count"`
	CustomerCount int64 `json:"customer_count"`
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// FinalPriceAfterDiscount — قیمت پس از اعمال درصد تخفیف
func FinalPriceAfterDiscount(price int64, discount float64) int64 {
	if discount <= 0 {
		return price
	}
	if discount >= 100 {
		return 0
	}
	return int64(float64(price) * (1 - discount/100))
}

// ModuleSubscription is the latest subscription of a module, including expired/cancelled entries.
type ModuleSubscription struct {
	ModuleCode  string     `json:"module_code"`
	ModuleName  string     `json:"module_name"`
	ExpiresAt   *time.Time `json:"expires_at"`
	IsActive    bool       `json:"is_active"`
	IsTrial     bool       `json:"is_trial"`
	CancelledAt *time.Time `json:"cancelled_at"`
}
