package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// ── واحدها ───────────────────────────────────────────────────────

type DepartmentRepo struct{ db *pgxpool.Pool }

func NewDepartmentRepo(db *pgxpool.Pool) *DepartmentRepo { return &DepartmentRepo{db: db} }

func (r *DepartmentRepo) Create(ctx context.Context, d *domain.Department) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_departments (id, tenant_id, code, name, description, lead_user_id, sort_order, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		d.ID, d.TenantID, d.Code, d.Name, d.Description, d.LeadUserID, d.SortOrder, d.IsActive)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("DEPARTMENT_CODE_TAKEN", "این کد واحد قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepartmentRepo) Update(ctx context.Context, d *domain.Department) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE ticket_departments
		   SET name=$3, description=$4, lead_user_id=$5, sort_order=$6, is_active=$7, updated_at=NOW()
		 WHERE tenant_id=$1 AND id=$2`,
		d.TenantID, d.ID, d.Name, d.Description, d.LeadUserID, d.SortOrder, d.IsActive)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEPARTMENT_NOT_FOUND", "واحد یافت نشد", 404)
	}
	return nil
}

func (r *DepartmentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM ticket_departments WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEPARTMENT_NOT_FOUND", "واحد یافت نشد", 404)
	}
	return nil
}

const deptSelect = `
	SELECT d.id, d.tenant_id, d.code, d.name, d.description, d.lead_user_id,
	       d.sort_order, d.is_active, d.created_at, d.updated_at,
	       COALESCE(u.full_name,''),
	       COALESCE((SELECT COUNT(*) FROM ticket_department_members m WHERE m.department_id = d.id), 0)
	FROM ticket_departments d
	LEFT JOIN users u ON u.id = d.lead_user_id`

func scanDept(row pgx.Row) (*domain.Department, error) {
	d := &domain.Department{}
	err := row.Scan(&d.ID, &d.TenantID, &d.Code, &d.Name, &d.Description, &d.LeadUserID,
		&d.SortOrder, &d.IsActive, &d.CreatedAt, &d.UpdatedAt, &d.LeadName, &d.MemberCount)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (r *DepartmentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Department, error) {
	d, err := scanDept(r.db.QueryRow(ctx, deptSelect+` WHERE d.tenant_id=$1 AND d.id=$2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("DEPARTMENT_NOT_FOUND", "واحد یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *DepartmentRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]domain.Department, error) {
	q := deptSelect + ` WHERE d.tenant_id=$1`
	if activeOnly {
		q += ` AND d.is_active = TRUE`
	}
	q += ` ORDER BY d.sort_order, d.name`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Department{}
	for rows.Next() {
		d, err := scanDept(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (r *DepartmentRepo) AddMember(ctx context.Context, m *domain.DepartmentMember) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_department_members (id, tenant_id, department_id, user_id)
		VALUES ($1,$2,$3,$4) ON CONFLICT (department_id, user_id) DO NOTHING`,
		m.ID, m.TenantID, m.DepartmentID, m.UserID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepartmentRepo) RemoveMember(ctx context.Context, tenantID, departmentID, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM ticket_department_members WHERE tenant_id=$1 AND department_id=$2 AND user_id=$3`,
		tenantID, departmentID, userID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepartmentRepo) ListMembers(ctx context.Context, tenantID, departmentID uuid.UUID) ([]domain.DepartmentMember, error) {
	rows, err := r.db.Query(ctx, `
		SELECT m.id, m.tenant_id, m.department_id, m.user_id, COALESCE(u.full_name,''), m.created_at
		FROM ticket_department_members m
		LEFT JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id=$1 AND m.department_id=$2
		ORDER BY u.full_name`, tenantID, departmentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.DepartmentMember{}
	for rows.Next() {
		var m domain.DepartmentMember
		if err := rows.Scan(&m.ID, &m.TenantID, &m.DepartmentID, &m.UserID, &m.UserName, &m.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ── دسته‌ها ──────────────────────────────────────────────────────

type CategoryRepo struct{ db *pgxpool.Pool }

func NewCategoryRepo(db *pgxpool.Pool) *CategoryRepo { return &CategoryRepo{db: db} }

func (r *CategoryRepo) Create(ctx context.Context, c *domain.Category) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_categories (id, tenant_id, code, name, description, department_id, sort_order, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		c.ID, c.TenantID, c.Code, c.Name, c.Description, c.DepartmentID, c.SortOrder, c.IsActive)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("CATEGORY_CODE_TAKEN", "این کد دسته قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *CategoryRepo) Update(ctx context.Context, c *domain.Category) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE ticket_categories
		   SET name=$3, description=$4, department_id=$5, sort_order=$6, is_active=$7, updated_at=NOW()
		 WHERE tenant_id=$1 AND id=$2`,
		c.TenantID, c.ID, c.Name, c.Description, c.DepartmentID, c.SortOrder, c.IsActive)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
	}
	return nil
}

func (r *CategoryRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM ticket_categories WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
	}
	return nil
}

const catSelect = `
	SELECT c.id, c.tenant_id, c.code, c.name, c.description, c.department_id,
	       c.sort_order, c.is_active, c.created_at, c.updated_at, COALESCE(d.name,'')
	FROM ticket_categories c
	LEFT JOIN ticket_departments d ON d.id = c.department_id`

func (r *CategoryRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Category, error) {
	c := &domain.Category{}
	err := r.db.QueryRow(ctx, catSelect+` WHERE c.tenant_id=$1 AND c.id=$2`, tenantID, id).
		Scan(&c.ID, &c.TenantID, &c.Code, &c.Name, &c.Description, &c.DepartmentID,
			&c.SortOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt, &c.DepartmentName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *CategoryRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]domain.Category, error) {
	q := catSelect + ` WHERE c.tenant_id=$1`
	if activeOnly {
		q += ` AND c.is_active = TRUE`
	}
	q += ` ORDER BY c.sort_order, c.name`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Category{}
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Code, &c.Name, &c.Description, &c.DepartmentID,
			&c.SortOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt, &c.DepartmentName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ── سیاست‌های SLA ────────────────────────────────────────────────

type SLARepo struct{ db *pgxpool.Pool }

func NewSLARepo(db *pgxpool.Pool) *SLARepo { return &SLARepo{db: db} }

func (r *SLARepo) Create(ctx context.Context, p *domain.SLAPolicy) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_sla_policies (id, tenant_id, name, category_id, priority, first_response_mins, resolution_mins, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		p.ID, p.TenantID, p.Name, p.CategoryID, p.Priority, p.FirstResponseMins, p.ResolutionMins, p.IsActive)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("SLA_DUPLICATE", "برای این ترکیب دسته و اولویت، سیاستی از قبل وجود دارد", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *SLARepo) Update(ctx context.Context, p *domain.SLAPolicy) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE ticket_sla_policies
		   SET name=$3, category_id=$4, priority=$5, first_response_mins=$6, resolution_mins=$7, is_active=$8, updated_at=NOW()
		 WHERE tenant_id=$1 AND id=$2`,
		p.TenantID, p.ID, p.Name, p.CategoryID, p.Priority, p.FirstResponseMins, p.ResolutionMins, p.IsActive)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("SLA_NOT_FOUND", "سیاست SLA یافت نشد", 404)
	}
	return nil
}

func (r *SLARepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM ticket_sla_policies WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("SLA_NOT_FOUND", "سیاست SLA یافت نشد", 404)
	}
	return nil
}

func (r *SLARepo) List(ctx context.Context, tenantID uuid.UUID) ([]domain.SLAPolicy, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.tenant_id, p.name, p.category_id, p.priority,
		       p.first_response_mins, p.resolution_mins, p.is_active, p.created_at, p.updated_at,
		       COALESCE(c.name,'')
		FROM ticket_sla_policies p
		LEFT JOIN ticket_categories c ON c.id = p.category_id
		WHERE p.tenant_id=$1
		ORDER BY p.category_id NULLS LAST, p.priority`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.SLAPolicy{}
	for rows.Next() {
		var p domain.SLAPolicy
		if err := rows.Scan(&p.ID, &p.TenantID, &p.Name, &p.CategoryID, &p.Priority,
			&p.FirstResponseMins, &p.ResolutionMins, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
			&p.CategoryName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
