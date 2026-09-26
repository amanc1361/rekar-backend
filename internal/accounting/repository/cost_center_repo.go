package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type costCenterRepo struct{ db *pgxpool.Pool }

func NewCostCenterRepo(db *pgxpool.Pool) domain.CostCenterRepository {
	return &costCenterRepo{db: db}
}

const ccDetailsCols = `
	floating_sub_id, tenant_id, center_type, annual_budget,
	manager_user_id, COALESCE(address,''), COALESCE(notes,''),
	created_at, updated_at
`

func scanCCDetails(row pgx.Row) (*domain.CostCenterDetails, error) {
	d := &domain.CostCenterDetails{}
	var ct string
	err := row.Scan(
		&d.FloatingSubID, &d.TenantID,
		&ct, &d.AnnualBudget,
		&d.ManagerUserID, &d.Address, &d.Notes,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	d.CenterType = domain.CostCenterType(ct)
	return d, nil
}

func (r *costCenterRepo) CreateDetails(ctx context.Context, d *domain.CostCenterDetails) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO cost_center_details
		  (floating_sub_id, tenant_id, center_type, annual_budget,
		   manager_user_id, address, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		d.FloatingSubID, d.TenantID, string(d.CenterType), d.AnnualBudget,
		d.ManagerUserID, d.Address, d.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("create cc details: %w", err))
	}
	return nil
}

func (r *costCenterRepo) GetDetails(
	ctx context.Context, tenantID, subID uuid.UUID,
) (*domain.CostCenterDetails, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+ccDetailsCols+` FROM cost_center_details WHERE floating_sub_id=$1 AND tenant_id=$2`,
		subID, tenantID)
	d, err := scanCCDetails(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CC_NOT_FOUND", "مرکز هزینه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *costCenterRepo) UpdateDetails(
	ctx context.Context, tenantID, subID uuid.UUID, in *domain.UpdateCostCenterInput,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE cost_center_details SET
			center_type = $1, annual_budget = $2,
			manager_user_id = $3, address = $4, notes = $5,
			updated_at = NOW()
		WHERE floating_sub_id = $6 AND tenant_id = $7`,
		string(in.CenterType), in.AnnualBudget,
		in.ManagerUserID, in.Address, in.Notes,
		subID, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CC_NOT_FOUND", "مرکز هزینه یافت نشد", 404)
	}
	return nil
}

func (r *costCenterRepo) DeleteDetails(ctx context.Context, tenantID, subID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM cost_center_details WHERE floating_sub_id=$1 AND tenant_id=$2`,
		subID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *costCenterRepo) ListCostCenters(
	ctx context.Context, tenantID uuid.UUID, centerType *domain.CostCenterType,
) ([]*domain.CostCenter, error) {
	args := []any{tenantID}
	where := []string{
		"fs.tenant_id = $1",
		"dt.code = 'cost_center'",
	}
	if centerType != nil {
		where = append(where, "ccd.center_type = $2")
		args = append(args, string(*centerType))
	}
	whereClause := strings.Join(where, " AND ")

	q := `
		SELECT fs.id, fs.tenant_id, fs.dimension_type_id, fs.code, fs.name, COALESCE(fs.description,''),
		       fs.is_active, fs.parent_id, COALESCE(fs.level,0), COALESCE(fs.path,fs.code),
		       fs.metadata, fs.created_at, fs.updated_at,
		       ccd.floating_sub_id, COALESCE(ccd.center_type,'department'), COALESCE(ccd.annual_budget,0),
		       ccd.manager_user_id, COALESCE(ccd.address,''), COALESCE(ccd.notes,''),
		       -- مرکز هزینه‌ی ساخته‌شده از «تفصیلی شناور» ردیف جزئیات ندارد؛ بدون COALESCE
		       -- اسکنِ NULL در time.Time کل فهرست را با ۵۰۰ از کار می‌انداخت.
		       COALESCE(ccd.created_at, fs.created_at), COALESCE(ccd.updated_at, fs.updated_at)
		FROM floating_subs fs
		JOIN dimension_types dt ON dt.id = fs.dimension_type_id
		LEFT JOIN cost_center_details ccd ON ccd.floating_sub_id = fs.id
		WHERE ` + whereClause + `
		ORDER BY fs.path`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.CostCenter{}
	for rows.Next() {
		cc := &domain.CostCenter{}
		var meta []byte
		var ccdSubID *uuid.UUID
		d := &domain.CostCenterDetails{}
		var ct string
		err := rows.Scan(
			&cc.ID, &cc.TenantID, &cc.DimensionTypeID, &cc.Code, &cc.Name, &cc.Description,
			&cc.IsActive, &cc.ParentID, &cc.Level, &cc.Path,
			&meta, &cc.CreatedAt, &cc.UpdatedAt,
			&ccdSubID, &ct, &d.AnnualBudget,
			&d.ManagerUserID, &d.Address, &d.Notes,
			&d.CreatedAt, &d.UpdatedAt,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		cc.Metadata = parseJSONMap(meta)
		if ccdSubID != nil {
			d.FloatingSubID = *ccdSubID
			d.TenantID = cc.TenantID
			d.CenterType = domain.CostCenterType(ct)
			cc.Details = d
		}
		result = append(result, cc)
	}
	return result, nil
}

func (r *costCenterRepo) GetCostCenter(
	ctx context.Context, tenantID, subID uuid.UUID,
) (*domain.CostCenter, error) {
	row := r.db.QueryRow(ctx, `
		SELECT fs.id, fs.tenant_id, fs.dimension_type_id, fs.code, fs.name, COALESCE(fs.description,''),
		       fs.is_active, fs.parent_id, COALESCE(fs.level,0), COALESCE(fs.path,fs.code),
		       fs.metadata, fs.created_at, fs.updated_at,
		       ccd.floating_sub_id, COALESCE(ccd.center_type,'department'), COALESCE(ccd.annual_budget,0),
		       ccd.manager_user_id, COALESCE(ccd.address,''), COALESCE(ccd.notes,''),
		       -- مرکز هزینه‌ی ساخته‌شده از «تفصیلی شناور» ردیف جزئیات ندارد؛ بدون COALESCE
		       -- اسکنِ NULL در time.Time کل فهرست را با ۵۰۰ از کار می‌انداخت.
		       COALESCE(ccd.created_at, fs.created_at), COALESCE(ccd.updated_at, fs.updated_at)
		FROM floating_subs fs
		LEFT JOIN cost_center_details ccd ON ccd.floating_sub_id = fs.id
		WHERE fs.id = $1 AND fs.tenant_id = $2`,
		subID, tenantID)

	cc := &domain.CostCenter{}
	var meta []byte
	var ccdSubID *uuid.UUID
	d := &domain.CostCenterDetails{}
	var ct string
	err := row.Scan(
		&cc.ID, &cc.TenantID, &cc.DimensionTypeID, &cc.Code, &cc.Name, &cc.Description,
		&cc.IsActive, &cc.ParentID, &cc.Level, &cc.Path,
		&meta, &cc.CreatedAt, &cc.UpdatedAt,
		&ccdSubID, &ct, &d.AnnualBudget,
		&d.ManagerUserID, &d.Address, &d.Notes,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CC_NOT_FOUND", "مرکز هزینه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	cc.Metadata = parseJSONMap(meta)
	if ccdSubID != nil {
		d.FloatingSubID = *ccdSubID
		d.TenantID = cc.TenantID
		d.CenterType = domain.CostCenterType(ct)
		cc.Details = d
	}
	return cc, nil
}
