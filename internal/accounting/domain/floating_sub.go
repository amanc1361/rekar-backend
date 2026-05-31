package domain

import (
	"time"

	"github.com/google/uuid"
)

// DimensionType نوع تفصیلی شناور
type DimensionType struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Code      string
	Name      string
	IsSystem  bool
	SortOrder int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FloatingSub عضو تفصیلی شناور
type FloatingSub struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	DimensionTypeID uuid.UUID
	Code            string
	Name            string
	Description     string
	IsActive        bool
	// سلسله‌مراتب
	ParentID  *uuid.UUID
	Level     int
	Path      string
	Metadata  map[string]any
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CreateDimensionTypeInput
type CreateDimensionTypeInput struct {
	TenantID  uuid.UUID
	Code      string
	Name      string
	IsSystem  bool
	SortOrder int
}

// CreateFloatingSubInput
type CreateFloatingSubInput struct {
	TenantID        uuid.UUID
	DimensionTypeID uuid.UUID
	Code            string // اگر خالی، خودکار محاسبه
	Name            string
	Description     string
	ParentID        *uuid.UUID
	Metadata        map[string]any
}

// UpdateFloatingSubInput
type UpdateFloatingSubInput struct {
	Name        string
	Description string
	IsActive    bool
	ParentID    *uuid.UUID
	Metadata    map[string]any
}

// SystemDimensionTypes انواع تفصیلی پیش‌فرض هر شرکت
var SystemDimensionTypes = []struct {
	Code      string
	Name      string
	SortOrder int
}{
	{"customer", "مشتری", 1},
	{"supplier", "تأمین‌کننده", 2},
	{"employee", "پرسنل", 3},
	{"bank_account", "حساب بانکی", 4},
	{"cost_center", "مرکز هزینه", 5},
	{"project", "پروژه", 6},
	{"shareholder", "سهامدار", 7},
	{"warehouse", "انبار", 8},
}
