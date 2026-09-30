package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type costCenterRepo struct {
	db       *pgxpool.Pool
	tafsilis domain.TafsiliRepository
}

// NewCostCenterRepo — مرکز هزینه و تفصیلی نوع‌دارش همیشه با هم ساخته،
// ویرایش و حذف می‌شوند (یک تراکنش)
func NewCostCenterRepo(db *pgxpool.Pool, tafsilis domain.TafsiliRepository) domain.CostCenterRepository {
	return &costCenterRepo{db: db, tafsilis: tafsilis}
}

const costCenterCols = `
	c.id, c.tenant_id, c.name, c.center_type, c.accounting_detail_id, t.code, c.description, c.is_active,
	EXISTS (SELECT 1 FROM journal_line_tafsilis j WHERE j.tafsili_id = c.accounting_detail_id), c.created_at`

func scanCostCenter(row pgx.Row) (*domain.CostCenter, error) {
	c := &domain.CostCenter{}
	var typ string
	err := row.Scan(&c.ID, &c.TenantID, &c.Name, &typ, &c.AccountingDetailID, &c.DetailCode, &c.Description, &c.IsActive, &c.InUse, &c.CreatedAt)
	c.CenterType = domain.CostCenterType(typ)
	return c, err
}

func costCenterErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return apperror.New("DUPLICATE_COST_CENTER", "مرکز هزینه‌ای با همین نام وجود دارد", 409)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("COST_CENTER_NOT_FOUND", "مرکز هزینه پیدا نشد", 404)
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return err
	}
	return apperror.ErrInternal.Wrap(err)
}

func (r *costCenterRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.CostCenter, error) {
	c, err := scanCostCenter(r.db.QueryRow(ctx, `SELECT `+costCenterCols+`
		FROM cost_centers c JOIN tafsili_accounts t ON t.id = c.accounting_detail_id
		WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, id))
	if err != nil {
		return nil, costCenterErr(err)
	}
	return c, nil
}

func (r *costCenterRepo) List(ctx context.Context, tenantID uuid.UUID, centerType *domain.CostCenterType) ([]*domain.CostCenter, error) {
	args := []any{tenantID}
	where := ""
	if centerType != nil {
		args = append(args, string(*centerType))
		where = " AND c.center_type = $2"
	}
	rows, err := r.db.Query(ctx, `SELECT `+costCenterCols+`
		FROM cost_centers c JOIN tafsili_accounts t ON t.id = c.accounting_detail_id
		WHERE c.tenant_id = $1`+where+` ORDER BY t.code`, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.CostCenter{}
	for rows.Next() {
		c, err := scanCostCenter(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Create — تفصیلی نوع‌دار (کد خودکار) و مرکز، در یک تراکنش
func (r *costCenterRepo) Create(ctx context.Context, tenantID uuid.UUID, in *domain.CostCenterInput) (*domain.CostCenter, error) {
	typ, _ := in.CenterType.TafsiliType()
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		detailID, err := r.tafsilis.CreateTx(ctx, tx, &domain.CreateTafsiliInput{TenantID: tenantID, TypeID: typ, Name: in.Name})
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO cost_centers (tenant_id, name, center_type, accounting_detail_id, description, is_active)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			tenantID, in.Name, string(in.CenterType), detailID, in.Description, in.IsActive).Scan(&id)
	})
	if err != nil {
		return nil, costCenterErr(err)
	}
	return r.Get(ctx, tenantID, id)
}

// Update — نام و وضعیت تفصیلی هم با مرکز هم‌گام می‌شود. تغییر نوع فقط وقتی
// تفصیلی در سندی نیامده: تفصیلی نوع تازه و کد تازه‌ی همان نوع می‌گیرد.
func (r *costCenterRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CostCenterInput) (*domain.CostCenter, error) {
	cur, err := r.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if in.CenterType != cur.CenterType {
			if cur.InUse {
				return apperror.New("COST_CENTER_IN_USE", "تفصیلی این مرکز در سند آمده؛ نوع آن قابل تغییر نیست", 409)
			}
			typ, _ := in.CenterType.TafsiliType()
			// همان کلید قفل tafsiliRepo.CreateTx برای کد تفصیلی این نوع
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tafsili:"+tenantID.String()+fmt.Sprint(typ)); err != nil {
				return err
			}
			var code *string
			if err := tx.QueryRow(ctx, `SELECT next_tafsili_code($1, $2, NULL)`, tenantID, typ).Scan(&code); err != nil {
				return err
			}
			if code == nil {
				return apperror.New("TAFSILI_CODE_EXHAUSTED", "ظرفیت کد این نوع تفصیلی پر شده است", 409)
			}
			if _, err := tx.Exec(ctx, `UPDATE tafsili_accounts SET type_id = $2, code = $3, updated_at = NOW() WHERE id = $1`,
				cur.AccountingDetailID, typ, *code); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE tafsili_accounts SET name = $2, is_active = $3, updated_at = NOW() WHERE id = $1`,
			cur.AccountingDetailID, in.Name, in.IsActive); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE cost_centers SET name = $3, center_type = $4, description = $5, is_active = $6, updated_at = NOW()
			 WHERE tenant_id = $1 AND id = $2`, tenantID, id, in.Name, string(in.CenterType), in.Description, in.IsActive)
		return err
	})
	if err != nil {
		return nil, costCenterErr(err)
	}
	return r.Get(ctx, tenantID, id)
}

// Delete — مرکز و تفصیلی‌اش؛ اگر تفصیلی در سند آمده، رد (غیرفعال کنید)
func (r *costCenterRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cur, err := r.Get(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if cur.InUse {
		return apperror.New("COST_CENTER_IN_USE", "تفصیلی این مرکز در سند آمده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM cost_centers WHERE tenant_id = $1 AND id = $2`, tenantID, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM tafsili_accounts WHERE id = $1`, cur.AccountingDetailID)
		return err
	})
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return apperror.New("COST_CENTER_IN_USE", "تفصیلی این مرکز جای دیگری استفاده شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
		}
		return costCenterErr(err)
	}
	return nil
}
