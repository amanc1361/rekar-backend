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

type DepartmentRepo struct{ db *pgxpool.Pool }

func NewDepartmentRepo(db *pgxpool.Pool) *DepartmentRepo { return &DepartmentRepo{db: db} }

func (r *DepartmentRepo) Create(ctx context.Context, d *domain.Department) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_departments (id, tenant_id, code, name, description, is_active)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)`,
		d.ID, d.TenantID, d.Code, d.Name, d.Description, d.IsActive)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("DEPT_CODE_TAKEN", "این کد دپارتمان قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepartmentRepo) Update(ctx context.Context, d *domain.Department) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_departments SET name=$3, description=NULLIF($4,''), is_active=$5, updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		d.TenantID, d.ID, d.Name, d.Description, d.IsActive)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEPT_NOT_FOUND", "دپارتمان یافت نشد", 404)
	}
	return nil
}

func (r *DepartmentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک کن آیا کارمندی به این دپارتمان متصل است
	var count int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_employees WHERE tenant_id=$1 AND department_id=$2`,
		tenantID, id).Scan(&count); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return apperror.New("DEPT_IN_USE",
			"این دپارتمان دارای کارمند است و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM pay_departments WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEPT_NOT_FOUND", "دپارتمان یافت نشد", 404)
	}
	return nil
}

func (r *DepartmentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Department, error) {
	d := &domain.Department{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, code, name, COALESCE(description,''), is_active, created_at, updated_at
		FROM pay_departments WHERE tenant_id=$1 AND id=$2`, tenantID, id,
	).Scan(&d.ID, &d.TenantID, &d.Code, &d.Name, &d.Description, &d.IsActive, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DEPT_NOT_FOUND", "دپارتمان یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *DepartmentRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Department, error) {
	d := &domain.Department{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, code, name, COALESCE(description,''), is_active, created_at, updated_at
		FROM pay_departments WHERE tenant_id=$1 AND code=$2`, tenantID, code,
	).Scan(&d.ID, &d.TenantID, &d.Code, &d.Name, &d.Description, &d.IsActive, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *DepartmentRepo) List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*domain.Department, error) {
	q := `SELECT id, tenant_id, code, name, COALESCE(description,''), is_active, created_at, updated_at
		FROM pay_departments WHERE tenant_id=$1`
	if !includeInactive {
		q += " AND is_active = TRUE"
	}
	q += " ORDER BY code"
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Department, 0)
	for rows.Next() {
		d := &domain.Department{}
		if err := rows.Scan(&d.ID, &d.TenantID, &d.Code, &d.Name, &d.Description, &d.IsActive, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, nil
}
