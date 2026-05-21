package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type auditLogRepo struct{ db *pgxpool.Pool }

func NewAuditLogRepo(db *pgxpool.Pool) domain.AuditLogRepository {
	return &auditLogRepo{db: db}
}

func (r *auditLogRepo) Log(ctx context.Context, e *domain.AuditLogEntry) error {
	var ipParam any
	if e.IPAddress != "" {
		ipParam = e.IPAddress
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO accounting_audit_log (
			tenant_id, entity_type, entity_id, action, user_id,
			before_data, after_data, note, ip_address, user_agent
		) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,NULLIF($10,''))`,
		e.TenantID, e.EntityType, e.EntityID, e.Action, e.UserID,
		jsonbMap(e.Before), jsonbMap(e.After), e.Note, ipParam, e.UserAgent)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
