package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ActivityLog — یک رکورد فعالیت در سطح شرکت
type ActivityLog struct {
	ID          uuid.UUID      `json:"id"`
	TenantID    uuid.UUID      `json:"tenant_id"`
	UserID      *uuid.UUID     `json:"user_id"`
	UserName    string         `json:"user_name"`
	Action      string         `json:"action"`
	EntityType  string         `json:"entity_type"`
	EntityID    *uuid.UUID     `json:"entity_id"`
	EntityLabel string         `json:"entity_label"`
	Summary     string         `json:"summary"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	IPAddress   string         `json:"ip_address,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

// RecordInput — ورودی ثبت یک فعالیت
type RecordInput struct {
	TenantID uuid.UUID
	UserID   *uuid.UUID
	// UserNameOverride — وقتی عامل، کاربر شرکت نیست (جلسه‌ی پشتیبانی):
	// نام نمایشی صریح به‌جای نام کاربر هدف ثبت می‌شود.
	UserNameOverride string
	Action           string // create | update | delete | confirm | void | post | ...
	EntityType       string // invoice | payment | product | customer | journal | ...
	EntityID         *uuid.UUID
	EntityLabel      string
	Summary          string
	Metadata         map[string]any
	IPAddress        string
}

// ListFilter — فیلترهای نمای صاحب شرکت
type ListFilter struct {
	TenantID   uuid.UUID
	UserID     *uuid.UUID // فیلتر بر اساس کاربر
	EntityType string     // فیلتر بر اساس نوع موجودیت
	Action     string     // فیلتر بر اساس عملیات
	From       *time.Time
	To         *time.Time
	Page       int
	PerPage    int
}

// ActivityRepository — مخزن لاگ فعالیت
type ActivityRepository interface {
	Record(ctx context.Context, in *RecordInput) error
	List(ctx context.Context, f ListFilter) ([]*ActivityLog, int64, error)
	// ListUsers — کاربرانی که فعالیت ثبت‌شده دارند (برای فیلتر کشویی)
	ListActiveUsers(ctx context.Context, tenantID uuid.UUID) ([]ActivityUser, error)
}

// ActivityUser — کاربر برای فیلتر
type ActivityUser struct {
	UserID   uuid.UUID `json:"user_id"`
	UserName string    `json:"user_name"`
}
