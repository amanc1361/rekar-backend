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

type AssetRepo struct{ db *pgxpool.Pool }

func NewAssetRepo(db *pgxpool.Pool) *AssetRepo { return &AssetRepo{db: db} }

const assetColumns = `a.id, a.tenant_id, a.category_id, a.asset_no, a.name,
	COALESCE(a.description,''), COALESCE(a.serial_no,''),
	a.purchase_date, a.in_service_date, a.acquisition_cost, a.salvage_value,
	a.depreciation_method, a.useful_life_months,
	COALESCE(a.declining_rate, 0), COALESCE(a.total_units, 0), a.units_produced_to_date,
	a.status, COALESCE(a.location,''), a.custodian_employee_id,
	a.accumulated_depreciation, a.last_depreciated_date,
	a.disposal_date, a.disposal_amount,
	a.created_at, a.updated_at,
	COALESCE(c.name,''), COALESCE(c.code,''),
	COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
	COALESCE(c.cost_account_code,''),
	COALESCE(c.accumulated_dep_account_code,''),
	COALESCE(c.dep_expense_account_code,'')`

const assetJoins = `FROM fa_assets a
	LEFT JOIN fa_categories c ON c.id = a.category_id
	LEFT JOIN pay_employees e ON e.id = a.custodian_employee_id`

func scanAsset(row pgx.Row) (*domain.Asset, error) {
	a := &domain.Asset{}
	err := row.Scan(
		&a.ID, &a.TenantID, &a.CategoryID, &a.AssetNo, &a.Name,
		&a.Description, &a.SerialNo,
		&a.PurchaseDate, &a.InServiceDate, &a.AcquisitionCost, &a.SalvageValue,
		&a.DepreciationMethod, &a.UsefulLifeMonths,
		&a.DecliningRate, &a.TotalUnits, &a.UnitsProducedToDate,
		&a.Status, &a.Location, &a.CustodianEmployeeID,
		&a.AccumulatedDepreciation, &a.LastDepreciatedDate,
		&a.DisposalDate, &a.DisposalAmount,
		&a.CreatedAt, &a.UpdatedAt,
		&a.CategoryName, &a.CategoryCode, &a.CustodianEmployeeName,
		&a.CategoryCostAccountCode, &a.CategoryAccDepAccCode, &a.CategoryDepExpAccCode,
	)
	if err != nil {
		return nil, err
	}
	a.CustodianEmployeeName = strings.TrimSpace(a.CustodianEmployeeName)
	return a, nil
}

func (r *AssetRepo) Create(ctx context.Context, a *domain.Asset) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	var decliningRate, totalUnits any
	if a.DecliningRate.IsPositive() {
		decliningRate = a.DecliningRate
	}
	if a.TotalUnits.IsPositive() {
		totalUnits = a.TotalUnits
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_assets (
			id, tenant_id, category_id, asset_no, name,
			description, serial_no,
			purchase_date, in_service_date, acquisition_cost, salvage_value,
			depreciation_method, useful_life_months,
			declining_rate, total_units, units_produced_to_date,
			status, location, custodian_employee_id,
			accumulated_depreciation
		) VALUES (
			$1,$2,$3,$4,$5,
			NULLIF($6,''),NULLIF($7,''),
			$8,$9,$10,$11,
			$12,$13,
			$14,$15,$16,
			$17,NULLIF($18,''),$19,
			$20
		)`,
		a.ID, a.TenantID, a.CategoryID, a.AssetNo, a.Name,
		a.Description, a.SerialNo,
		a.PurchaseDate, a.InServiceDate, a.AcquisitionCost, a.SalvageValue,
		a.DepreciationMethod, a.UsefulLifeMonths,
		decliningRate, totalUnits, a.UnitsProducedToDate,
		a.Status, a.Location, a.CustodianEmployeeID,
		a.AccumulatedDepreciation,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("ASSET_NO_TAKEN", "این شماره دارایی قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *AssetRepo) Update(ctx context.Context, a *domain.Asset) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE fa_assets SET
			name=$3,
			description=NULLIF($4,''),
			serial_no=NULLIF($5,''),
			location=NULLIF($6,''),
			custodian_employee_id=$7,
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID,
		a.Name, a.Description, a.SerialNo, a.Location, a.CustodianEmployeeID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
	}
	return nil
}

func (r *AssetRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: دارایی با استهلاک ثبت‌شده قابل حذف نیست
	var hasDep int
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM fa_depreciation_lines WHERE tenant_id=$1 AND asset_id=$2`,
		tenantID, id).Scan(&hasDep); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if hasDep > 0 {
		return apperror.New("ASSET_HAS_DEPRECIATION",
			"این دارایی دارای استهلاک ثبت‌شده است — قابل حذف نیست", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM fa_assets WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
	}
	return nil
}

func (r *AssetRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Asset, error) {
	a, err := scanAsset(r.db.QueryRow(ctx,
		`SELECT `+assetColumns+` `+assetJoins+` WHERE a.tenant_id=$1 AND a.id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *AssetRepo) GetByAssetNo(ctx context.Context, tenantID uuid.UUID, assetNo string) (*domain.Asset, error) {
	a, err := scanAsset(r.db.QueryRow(ctx,
		`SELECT `+assetColumns+` `+assetJoins+` WHERE a.tenant_id=$1 AND a.asset_no=$2`,
		tenantID, assetNo))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *AssetRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.AssetListFilter) ([]*domain.Asset, int64, error) {
	args := []any{tenantID}
	conds := []string{"a.tenant_id=$1"}
	if filter.CategoryID != nil {
		args = append(args, *filter.CategoryID)
		conds = append(conds, "a.category_id=$"+itoa(len(args)))
	}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "a.status=$"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(a.asset_no ILIKE $"+i+" OR a.name ILIKE $"+i+" OR a.serial_no ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM fa_assets a WHERE `+where, args...).Scan(&total); err != nil {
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
	q := `SELECT ` + assetColumns + ` ` + assetJoins + `
		WHERE ` + where + `
		ORDER BY a.asset_no
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Asset, 0)
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, total, nil
}

// ListActiveForDepreciation — دارایی‌هایی که برای محاسبه استهلاک ماهانه واجد شرایطند:
//   - status = active
//   - هنوز کاملاً مستهلک نشده‌اند (accumulated_dep < cost - salvage)
//   - واگذار نشده‌اند
func (r *AssetRepo) ListActiveForDepreciation(ctx context.Context, tenantID uuid.UUID) ([]*domain.Asset, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+assetColumns+` `+assetJoins+`
		 WHERE a.tenant_id=$1
		   AND a.status = 'active'
		   AND a.disposal_date IS NULL
		   AND a.accumulated_depreciation < (a.acquisition_cost - a.salvage_value)
		 ORDER BY a.asset_no`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Asset, 0)
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *AssetRepo) UpdateAccumulatedDep(ctx context.Context, tenantID, assetID uuid.UUID, amount, lastDate string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fa_assets SET
			accumulated_depreciation = accumulated_depreciation + $3::numeric,
			last_depreciated_date = $4::date,
			updated_at = NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, assetID, amount, lastDate)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *AssetRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.AssetStatus) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE fa_assets SET status=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
	}
	return nil
}

// NextAssetNo — فرمت FA-NNNNNN
func (r *AssetRepo) NextAssetNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(asset_no FROM 4)::int), 0)
		FROM fa_assets
		WHERE tenant_id=$1 AND asset_no ~ '^FA-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("FA-%06d", maxNum+1), nil
}

// UpdateAcquisitionCost — افزایش بهای تمام‌شده (برای maintenance capitalized)
func (r *AssetRepo) UpdateAcquisitionCost(ctx context.Context, tenantID, id uuid.UUID, addAmount string) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE fa_assets SET
			acquisition_cost = acquisition_cost + $3::numeric,
			updated_at = NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, addAmount)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
	}
	return nil
}

// MarkDisposed — علامت‌گذاری دارایی به‌عنوان واگذار/معدوم شده
func (r *AssetRepo) MarkDisposed(ctx context.Context, tenantID, id uuid.UUID, status domain.AssetStatus, disposalDate string, disposalAmount string) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE fa_assets SET
			status = $3,
			disposal_date = $4::date,
			disposal_amount = $5::numeric,
			updated_at = NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status, disposalDate, disposalAmount)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ASSET_NOT_FOUND", "دارایی یافت نشد", 404)
	}
	return nil
}
