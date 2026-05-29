package domain

import (
	"time"

	"github.com/google/uuid"
)

// ── Department (دپارتمان) ─────────────────────────────────────────

type Department struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CreateDepartmentInput struct {
	Code        string
	Name        string
	Description string
	IsActive    bool
}

type UpdateDepartmentInput struct {
	Name        string
	Description string
	IsActive    bool
}

// ── Position (سمت) ────────────────────────────────────────────────

type Position struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Code           string
	Title          string
	DepartmentID   *uuid.UUID
	Description    string
	IsActive       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// نمایش
	DepartmentName string
}

type CreatePositionInput struct {
	Code         string
	Title        string
	DepartmentID *uuid.UUID
	Description  string
	IsActive     bool
}

type UpdatePositionInput struct {
	Title        string
	DepartmentID *uuid.UUID
	Description  string
	IsActive     bool
}
