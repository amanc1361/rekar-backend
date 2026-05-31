package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type MaintenanceRepo struct{ db *pgxpool.Pool }

func NewMaintenanceRepo(db *pgxpool.Pool) *MaintenanceRepo { return &MaintenanceRepo{db: db} }

const maintColumns = `m.id, m.tenant_id, m.asset_id, m.maintenance_no, m.maintenance_type, m.maintenance_date,
	m.description, m.cost, COALESCE(m.vendor,''), m.capitalize, m.performed_by,
	m.journal_entry_id, COALESCE(m.notes,''),
	m.created_at, m.updated_at,
	COALESCE(a.asset_no,''), COALESCE(a.name,''),
	COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
	COALESCE(c.name,''), COALESCE(c.cost_account_code,'')`

const maintJoins = `FROM fa_maintenance m
	LEFT JOIN fa_assets a ON a.id = m.asset_id
	LEFT JOIN fa_categories c ON c.id = a.category_id
	LEFT JOIN pay_employees e ON e.id = m.performed_by`

func scanMaintenance(row pgx.Row) (*domain.Maintenance, error) {
	m := &domain.Maintenance{}
	err := row.Scan(
		&m.ID, &m.TenantID, &m.AssetID, &m.MaintenanceNo, &m.MaintenanceType, &m.MaintenanceDate,
		&m.Description, &m.Cost, &m.Vendor, &m.Capitalize, &m.PerformedBy,
		&m.JournalEntryID, &m.Notes,
		&m.CreatedAt, &m.UpdatedAt,
		&m.AssetNo, &m.AssetName,
		&m.PerformedByName,
		&m.CategoryName, &m.CategoryCostAccountCode,
	)
	if err != nil {
		return nil, err
	}
	m.AssetName = strings.TrimSpace(m.AssetName)
	m.PerformedByName = strings.TrimSpace(m.PerformedByName)
	return m, nil
}

func (r *MaintenanceRepo) Create(ctx context.Context, m *domain.Maintenance) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_maintenance (
			id, tenant_id, asset_id, maintenance_no, maintenance_type, maintenance_date,
			description, cost, vendor, capitalize, performed_by, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,NULLIF($12,''))`,
		m.ID, m.TenantID, m.AssetID, m.MaintenanceNo, m.MaintenanceType, m.MaintenanceDate,
		m.Description, m.Cost, m.Vendor, m.Capitalize, m.PerformedBy, m.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("MAINT_NO_TAKEN", "این شماره تعمیر قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *MaintenanceRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// نمی‌توان حذف کرد اگر سند صادر شده
	var jeID *uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT journal_entry_id FROM fa_maintenance WHERE tenant_id=$1 AND id=$2`,
		tenantID, id).Scan(&jeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("MAINT_NOT_FOUND", "تعمیر یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if jeID != nil {
		return apperror.New("MAINT_HAS_JE",
			"این تعمیر دارای سند حسابداری است و قابل حذف نیست", 409)
	}
	_, err = r.db.Exec(ctx,
		`DELETE FROM fa_maintenance WHERE tenant_id=$1 AND id=$2`,
		tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *MaintenanceRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Maintenance, error) {
	m, err := scanMaintenance(r.db.QueryRow(ctx,
		`SELECT `+maintColumns+` `+maintJoins+` WHERE m.tenant_id=$1 AND m.id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("MAINT_NOT_FOUND", "تعمیر یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return m, nil
}

func (r *MaintenanceRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.MaintenanceListFilter) ([]*domain.Maintenance, int64, error) {
	args := []any{tenantID}
	conds := []string{"m.tenant_id=$1"}
	if filter.AssetID != nil {
		args = append(args, *filter.AssetID)
		conds = append(conds, "m.asset_id=$"+itoa(len(args)))
	}
	if filter.MaintenanceType != nil {
		args = append(args, *filter.MaintenanceType)
		conds = append(conds, "m.maintenance_type=$"+itoa(len(args)))
	}
	if filter.StartDate != nil {
		args = append(args, *filter.StartDate)
		conds = append(conds, "m.maintenance_date>=$"+itoa(len(args)))
	}
	if filter.EndDate != nil {
		args = append(args, *filter.EndDate)
		conds = append(conds, "m.maintenance_date<=$"+itoa(len(args)))
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM fa_maintenance m WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)
	q := `SELECT ` + maintColumns + ` ` + maintJoins + `
		WHERE ` + where + `
		ORDER BY m.maintenance_date DESC, m.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Maintenance, 0)
	for rows.Next() {
		m, err := scanMaintenance(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, total, nil
}

func (r *MaintenanceRepo) ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.Maintenance, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+maintColumns+` `+maintJoins+`
		 WHERE m.tenant_id=$1 AND m.asset_id=$2
		 ORDER BY m.maintenance_date DESC`,
		tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Maintenance, 0)
	for rows.Next() {
		m, err := scanMaintenance(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *MaintenanceRepo) SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE fa_maintenance SET journal_entry_id=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, journalEntryID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("MAINT_NOT_FOUND", "تعمیر یافت نشد", 404)
	}
	return nil
}

func (r *MaintenanceRepo) NextMaintenanceNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(maintenance_no FROM 5)::int), 0)
		FROM fa_maintenance
		WHERE tenant_id=$1 AND maintenance_no ~ '^MNT-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("MNT-%06d", maxNum+1), nil
}
