package domain

import (
	"context"

	"github.com/google/uuid"
)

type AdminRepository interface {
	GetByUsername(ctx context.Context, username string) (*PlatformAdmin, error)
	GetByID(ctx context.Context, id uuid.UUID) (*PlatformAdmin, error)
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
	UpdatePassword(ctx context.Context, id uuid.UUID, newHash string) error
}

type ContactRepository interface {
	Create(ctx context.Context, m *ContactMessage) error
	List(ctx context.Context, status string, page, perPage int) ([]*ContactMessage, int64, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ContactMessage, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status ContactStatus, note string) error
	Delete(ctx context.Context, id uuid.UUID) error
	CountNew(ctx context.Context) (int64, error)
}

// StatsRepository — کوئری‌های تجمیعی برای داشبورد
type StatsRepository interface {
	Dashboard(ctx context.Context) (*DashboardStats, error)
	ListUsers(ctx context.Context, search string, page, perPage int) ([]*UserListItem, int64, error)
	ListSubscriptions(ctx context.Context, status string, page, perPage int) ([]*SubscriptionListItem, int64, error)
}

// CatalogRepository — ماژول‌ها و عملیات روی کاربران/پلن‌ها
type CatalogRepository interface {
	ListModules(ctx context.Context) ([]*Module, error)
	SetUserActive(ctx context.Context, userID uuid.UUID, active bool) error
	PlanHasSubscribers(ctx context.Context, planID uuid.UUID) (bool, error)
}
