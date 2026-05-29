package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type PositionRepo struct{ db *pgxpool.Pool }

func NewPositionRepo(db *pgxpool.Pool) *PositionRepo { return &PositionRepo{db: db} }

const positionSelectColumns = `p.id, p.tenant_id, p.code, p.title, p.department_id,
	COALESCE(p.description,''), p.is_active, p.created_at, p.updated_at, COALESCE(d.name,'')`

func scanPosition(row pgx.Row) (*domain.Position, error) {
	p := &domain.Position{}
	err := row.Scan(&p.ID, &p.TenantID, &p.Code, &p.Title, &p.DepartmentID,
		&p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt, &p.DepartmentName)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *PositionRepo) Create(ctx context.Context, p *domain.Position) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_positions (id, tenant_id, code, title, department_id, description, is_active)
		VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7)`,
		p.ID, p.TenantID, p.Code, p.Title, p.DepartmentID, p.Description, p.IsActive)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("POSITION_CODE_TAKEN", "این کد سمت قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *PositionRepo) Update(ctx context.Context, p *domain.Position) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_positions SET title=$3, department_id=$4, description=NULLIF($5,''),
		       is_active=$6, updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		p.TenantID, p.ID, p.Title, p.DepartmentID, p.Description, p.IsActive)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("POSITION_NOT_FOUND", "سمت یافت نشد", 404)
	}
	return nil
}

func (r *PositionRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	var count int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_employees WHERE tenant_id=$1 AND position_id=$2`,
		tenantID, id).Scan(&count); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return apperror.New("POSITION_IN_USE",
			"این سمت دارای کارمند است و قابل حذف نیست", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM pay_positions WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("POSITION_NOT_FOUND", "سمت یافت نشد", 404)
	}
	return nil
}

func (r *PositionRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Position, error) {
	p, err := scanPosition(r.db.QueryRow(ctx, `
		SELECT `+positionSelectColumns+`
		FROM pay_positions p LEFT JOIN pay_departments d ON d.id = p.department_id
		WHERE p.tenant_id=$1 AND p.id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("POSITION_NOT_FOUND", "سمت یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *PositionRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Position, error) {
	p, err := scanPosition(r.db.QueryRow(ctx, `
		SELECT `+positionSelectColumns+`
		FROM pay_positions p LEFT JOIN pay_departments d ON d.id = p.department_id
		WHERE p.tenant_id=$1 AND p.code=$2`, tenantID, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *PositionRepo) List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*domain.Position, error) {
	q := `SELECT ` + positionSelectColumns + `
		FROM pay_positions p LEFT JOIN pay_departments d ON d.id = p.department_id
		WHERE p.tenant_id=$1`
	if !includeInactive {
		q += " AND p.is_active = TRUE"
	}
	q += " ORDER BY p.code"
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Position, 0)
	for rows.Next() {
		p, err := scanPosition(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}
