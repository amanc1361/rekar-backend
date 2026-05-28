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
	Modules         []string       `json:"modules"`      // کدهای ماژول
	MaxUsers        int            `json:"max_users"`
	Limits          map[string]any `json:"limits"`       // سایر محدودیت‌ها
	DisplayOrder    int            `json:"display_order"`
	CreatedAt       time.Time      `json:"created_at"`
}
