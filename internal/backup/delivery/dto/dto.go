package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/backup/domain"
)

// ── Backup ────────────────────────────────────────────

type BackupResponse struct {
	ID            string  `json:"id"`
	TenantID      string  `json:"tenant_id"`
	Format        string  `json:"format"`
	Status        string  `json:"status"`
	FileSizeBytes int64   `json:"file_size_bytes"`
	SHA256        string  `json:"sha256,omitempty"`
	IsScheduled   bool    `json:"is_scheduled"`
	TableCounts   any     `json:"table_counts,omitempty"`
	ErrorMessage  string  `json:"error_message,omitempty"`
	EmailSentTo   string  `json:"email_sent_to,omitempty"`
	EmailSentAt   *string `json:"email_sent_at,omitempty"`
	StartedAt     *string `json:"started_at,omitempty"`
	CompletedAt   *string `json:"completed_at,omitempty"`
	ExpiresAt     *string `json:"expires_at,omitempty"`
	CreatedAt     string  `json:"created_at"`
}

func BackupToResponse(b *domain.Backup) *BackupResponse {
	r := &BackupResponse{
		ID: b.ID.String(), TenantID: b.TenantID.String(),
		Format: string(b.Format), Status: string(b.Status),
		FileSizeBytes: b.FileSizeBytes, SHA256: b.SHA256,
		IsScheduled: b.IsScheduled, ErrorMessage: b.ErrorMessage,
		EmailSentTo: b.EmailSentTo,
		CreatedAt:   b.CreatedAt.Format(time.RFC3339),
	}
	if len(b.TableCounts) > 0 {
		var tc any
		_ = json.Unmarshal(b.TableCounts, &tc)
		r.TableCounts = tc
	}
	if b.EmailSentAt != nil {
		v := b.EmailSentAt.Format(time.RFC3339)
		r.EmailSentAt = &v
	}
	if b.StartedAt != nil {
		v := b.StartedAt.Format(time.RFC3339)
		r.StartedAt = &v
	}
	if b.CompletedAt != nil {
		v := b.CompletedAt.Format(time.RFC3339)
		r.CompletedAt = &v
	}
	if b.ExpiresAt != nil {
		v := b.ExpiresAt.Format(time.RFC3339)
		r.ExpiresAt = &v
	}
	return r
}

type CreateBackupRequest struct {
	Format  string `json:"format"`   // "json" | "sql"
	EmailTo string `json:"email_to"` // optional
}

type SendEmailRequest struct {
	EmailTo string `json:"email_to"`
}

type RestoreRequest struct {
	NewTenantName string `json:"new_tenant_name"`
}

// ── Schedule ──────────────────────────────────────────

type ScheduleResponse struct {
	TenantID       string  `json:"tenant_id"`
	IsActive       bool    `json:"is_active"`
	Frequency      string  `json:"frequency"`
	Format         string  `json:"format"`
	RetentionCount int     `json:"retention_count"`
	EmailTo        string  `json:"email_to"`
	RunHour        int     `json:"run_hour"`
	LastRunAt      *string `json:"last_run_at"`
	NextRunAt      *string `json:"next_run_at"`
}

func ScheduleToResponse(s *domain.Schedule) *ScheduleResponse {
	r := &ScheduleResponse{
		TenantID: s.TenantID.String(), IsActive: s.IsActive,
		Frequency: string(s.Frequency), Format: string(s.Format),
		RetentionCount: s.RetentionCount, EmailTo: s.EmailTo,
		RunHour: s.RunHour,
	}
	if s.LastRunAt != nil {
		v := s.LastRunAt.Format(time.RFC3339)
		r.LastRunAt = &v
	}
	if s.NextRunAt != nil {
		v := s.NextRunAt.Format(time.RFC3339)
		r.NextRunAt = &v
	}
	return r
}

type SaveScheduleRequest struct {
	IsActive       bool   `json:"is_active"`
	Frequency      string `json:"frequency"`
	Format         string `json:"format"`
	RetentionCount int    `json:"retention_count"`
	EmailTo        string `json:"email_to"`
	RunHour        int    `json:"run_hour"`
}

// ── Restore Result ───────────────────────────────────

type RestoreResponse struct {
	NewTenantID   uuid.UUID        `json:"new_tenant_id"`
	NewTenantName string           `json:"new_tenant_name"`
	TableCounts   map[string]int64 `json:"table_counts"`
	DurationSec   float64          `json:"duration_sec"`
}
