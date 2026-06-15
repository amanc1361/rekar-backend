package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type ConfigRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*Config, error)
	Upsert(ctx context.Context, c *Config) error
	UpdateToken(ctx context.Context, tenantID uuid.UUID, token string, expiresAt time.Time) error
}

type SubmissionRepository interface {
	Create(ctx context.Context, s *Submission) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Submission, error)
	GetBySalesDocument(ctx context.Context, salesDocID, tenantID uuid.UUID) (*Submission, error)
	List(ctx context.Context, tenantID uuid.UUID, status *SubmissionStatus, page, perPage int) ([]*Submission, int64, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status SubmissionStatus, fields map[string]any) error
	// NextSerial — شماره‌ی ترتیبی بعدی صورتحساب برای این مؤدی (برای ساخت شناسه مالیاتی)
	NextSerial(ctx context.Context, tenantID uuid.UUID) (int64, error)
}
