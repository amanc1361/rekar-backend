package domain

import (
	"context"

	"github.com/google/uuid"
)

type BackupRepository interface {
	Create(ctx context.Context, b *Backup) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Backup, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status Status, fields map[string]any) error
	List(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*Backup, int64, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	ListOlderThanKeep(ctx context.Context, tenantID uuid.UUID, keep int) ([]*Backup, error)
}

type ScheduleRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*Schedule, error)
	Save(ctx context.Context, s *Schedule) error
	DueSchedules(ctx context.Context) ([]*Schedule, error)
}
