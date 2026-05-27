package domain

import (
	"time"

	"github.com/google/uuid"
)

type Status    string
type Format    string
type Frequency string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

const (
	FormatJSON Format = "json"
	FormatSQL  Format = "sql"
)

const (
	FreqDaily   Frequency = "daily"
	FreqWeekly  Frequency = "weekly"
	FreqMonthly Frequency = "monthly"
)

type Backup struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	Format        Format
	Status        Status
	FilePath      string
	FileSizeBytes int64
	SHA256        string
	IsScheduled   bool
	TableCounts   []byte
	ErrorMessage  string
	EmailSentTo   string
	EmailSentAt   *time.Time
	CreatedBy     *uuid.UUID
	StartedAt     *time.Time
	CompletedAt   *time.Time
	ExpiresAt     *time.Time
	CreatedAt     time.Time
}

type Schedule struct {
	TenantID       uuid.UUID
	IsActive       bool
	Frequency      Frequency
	Format         Format
	RetentionCount int
	EmailTo        string
	RunHour        int
	LastRunAt      *time.Time
	NextRunAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
