package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type projectRepo struct{ db *pgxpool.Pool }

func NewProjectRepo(db *pgxpool.Pool) domain.ProjectRepository {
	return &projectRepo{db: db}
}

const projectDetailsCols = `
	floating_sub_id, tenant_id, start_date, end_date, actual_end_date,
	status, budget_amount, contract_amount, manager_user_id, customer_sub_id,
	progress_percent, COALESCE(notes,''), created_at, updated_at
`

func scanProjectDetails(row pgx.Row) (*domain.ProjectDetails, error) {
	d := &domain.ProjectDetails{}
	var status string
	err := row.Scan(
		&d.FloatingSubID, &d.TenantID,
		&d.StartDate, &d.EndDate, &d.ActualEndDate,
		&status, &d.BudgetAmount, &d.ContractAmount,
		&d.ManagerUserID, &d.CustomerSubID,
		&d.ProgressPercent, &d.Notes,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	d.Status = domain.ProjectStatus(status)
	return d, nil
}

func (r *projectRepo) CreateDetails(ctx context.Context, d *domain.ProjectDetails) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO project_details
		  (floating_sub_id, tenant_id, start_date, end_date, status,
		   budget_amount, contract_amount, manager_user_id, customer_sub_id, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		d.FloatingSubID, d.TenantID,
		d.StartDate, d.EndDate, string(d.Status),
		d.BudgetAmount, d.ContractAmount,
		d.ManagerUserID, d.CustomerSubID, d.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("create project details: %w", err))
	}
	return nil
}

func (r *projectRepo) GetDetails(
	ctx context.Context, tenantID, subID uuid.UUID,
) (*domain.ProjectDetails, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+projectDetailsCols+` FROM project_details WHERE floating_sub_id=$1 AND tenant_id=$2`,
		subID, tenantID)
	d, err := scanProjectDetails(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PROJECT_NOT_FOUND", "پروژه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *projectRepo) UpdateDetails(
	ctx context.Context, tenantID, subID uuid.UUID, in *domain.UpdateProjectInput,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE project_details SET
			start_date = $1, end_date = $2, actual_end_date = $3,
			status = $4, budget_amount = $5, contract_amount = $6,
			manager_user_id = $7, customer_sub_id = $8,
			progress_percent = $9, notes = $10, updated_at = NOW()
		WHERE floating_sub_id = $11 AND tenant_id = $12`,
		in.StartDate, in.EndDate, in.ActualEndDate,
		string(in.Status), in.BudgetAmount, in.ContractAmount,
		in.ManagerUserID, in.CustomerSubID,
		in.ProgressPercent, in.Notes,
		subID, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("PROJECT_NOT_FOUND", "پروژه یافت نشد", 404)
	}
	return nil
}

func (r *projectRepo) DeleteDetails(ctx context.Context, tenantID, subID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM project_details WHERE floating_sub_id=$1 AND tenant_id=$2`,
		subID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *projectRepo) ListProjects(
	ctx context.Context, tenantID uuid.UUID, status *domain.ProjectStatus,
	page, perPage int,
) ([]*domain.Project, int64, error) {
	args := []any{tenantID}
	where := []string{
		"fs.tenant_id = $1",
		"dt.code = 'project'",
	}
	i := 2
	if status != nil {
		where = append(where, fmt.Sprintf("pd.status = $%d", i))
		args = append(args, string(*status))
		i++
	}
	whereClause := joinStrings(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM floating_subs fs
		 JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		 LEFT JOIN project_details pd ON pd.floating_sub_id = fs.id
		 WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	args = append(args, perPage, (page-1)*perPage)

	q := `
		SELECT fs.id, fs.tenant_id, fs.dimension_type_id, fs.code, fs.name, COALESCE(fs.description,''),
		       fs.is_active, fs.parent_id, COALESCE(fs.level,0), COALESCE(fs.path,fs.code),
		       fs.metadata, fs.created_at, fs.updated_at,
		       pd.floating_sub_id, pd.start_date, pd.end_date, pd.actual_end_date,
		       COALESCE(pd.status,'planning'), COALESCE(pd.budget_amount,0), COALESCE(pd.contract_amount,0),
		       pd.manager_user_id, pd.customer_sub_id,
		       COALESCE(pd.progress_percent,0), COALESCE(pd.notes,''),
		       -- پروژه‌ی ساخته‌شده از «تفصیلی شناور» ردیف جزئیات ندارد؛ بدون COALESCE
		       -- اسکنِ NULL در time.Time کل فهرست را با ۵۰۰ از کار می‌انداخت.
		       COALESCE(pd.created_at, fs.created_at), COALESCE(pd.updated_at, fs.updated_at)
		FROM floating_subs fs
		JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		LEFT JOIN project_details pd ON pd.floating_sub_id = fs.id
		WHERE ` + whereClause + fmt.Sprintf(`
		ORDER BY fs.code
		LIMIT $%d OFFSET $%d`, i, i+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.Project{}
	for rows.Next() {
		p := &domain.Project{}
		var meta []byte
		var pdSubID *uuid.UUID
		d := &domain.ProjectDetails{}
		var status string
		err := rows.Scan(
			&p.ID, &p.TenantID, &p.DimensionTypeID, &p.Code, &p.Name, &p.Description,
			&p.IsActive, &p.ParentID, &p.Level, &p.Path,
			&meta, &p.CreatedAt, &p.UpdatedAt,
			&pdSubID, &d.StartDate, &d.EndDate, &d.ActualEndDate,
			&status, &d.BudgetAmount, &d.ContractAmount,
			&d.ManagerUserID, &d.CustomerSubID,
			&d.ProgressPercent, &d.Notes,
			&d.CreatedAt, &d.UpdatedAt,
		)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		p.Metadata = parseJSONMap(meta)
		if pdSubID != nil {
			d.FloatingSubID = *pdSubID
			d.TenantID = p.TenantID
			d.Status = domain.ProjectStatus(status)
			p.Details = d
		}
		result = append(result, p)
	}
	return result, total, nil
}

func (r *projectRepo) GetProject(
	ctx context.Context, tenantID, subID uuid.UUID,
) (*domain.Project, error) {
	row := r.db.QueryRow(ctx, `
		SELECT fs.id, fs.tenant_id, fs.dimension_type_id, fs.code, fs.name, COALESCE(fs.description,''),
		       fs.is_active, fs.parent_id, COALESCE(fs.level,0), COALESCE(fs.path,fs.code),
		       fs.metadata, fs.created_at, fs.updated_at,
		       pd.floating_sub_id, pd.start_date, pd.end_date, pd.actual_end_date,
		       COALESCE(pd.status,'planning'), COALESCE(pd.budget_amount,0), COALESCE(pd.contract_amount,0),
		       pd.manager_user_id, pd.customer_sub_id,
		       COALESCE(pd.progress_percent,0), COALESCE(pd.notes,''),
		       -- پروژه‌ی ساخته‌شده از «تفصیلی شناور» ردیف جزئیات ندارد؛ بدون COALESCE
		       -- اسکنِ NULL در time.Time کل فهرست را با ۵۰۰ از کار می‌انداخت.
		       COALESCE(pd.created_at, fs.created_at), COALESCE(pd.updated_at, fs.updated_at)
		FROM floating_subs fs
		LEFT JOIN project_details pd ON pd.floating_sub_id = fs.id
		WHERE fs.id = $1 AND fs.tenant_id = $2`,
		subID, tenantID)

	p := &domain.Project{}
	var meta []byte
	var pdSubID *uuid.UUID
	d := &domain.ProjectDetails{}
	var status string
	var bAmt, cAmt decimal.Decimal
	err := row.Scan(
		&p.ID, &p.TenantID, &p.DimensionTypeID, &p.Code, &p.Name, &p.Description,
		&p.IsActive, &p.ParentID, &p.Level, &p.Path,
		&meta, &p.CreatedAt, &p.UpdatedAt,
		&pdSubID, &d.StartDate, &d.EndDate, &d.ActualEndDate,
		&status, &bAmt, &cAmt,
		&d.ManagerUserID, &d.CustomerSubID,
		&d.ProgressPercent, &d.Notes,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PROJECT_NOT_FOUND", "پروژه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	p.Metadata = parseJSONMap(meta)
	if pdSubID != nil {
		d.FloatingSubID = *pdSubID
		d.TenantID = p.TenantID
		d.Status = domain.ProjectStatus(status)
		d.BudgetAmount = bAmt
		d.ContractAmount = cAmt
		p.Details = d
	}
	return p, nil
}

// helper - join strings without strings package (already imported elsewhere)
func joinStrings(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	result := parts[0]
	for i := 1; i < len(parts); i++ {
		result += sep + parts[i]
	}
	return result
}
