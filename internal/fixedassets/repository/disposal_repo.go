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

type DisposalRepo struct{ db *pgxpool.Pool }

func NewDisposalRepo(db *pgxpool.Pool) *DisposalRepo { return &DisposalRepo{db: db} }

const disposalColumns = `d.id, d.tenant_id, d.asset_id, d.disposal_no, d.disposal_type, d.disposal_date,
	d.acquisition_cost_snapshot, d.accumulated_dep_snapshot, d.book_value_snapshot,
	d.sale_amount, d.gain_loss,
	COALESCE(d.buyer_name,''), COALESCE(d.reason,''),
	d.journal_entry_id, d.created_at,
	COALESCE(a.asset_no,''), COALESCE(a.name,''),
	COALESCE(c.name,''),
	COALESCE(c.cost_account_code,''),
	COALESCE(c.accumulated_dep_account_code,'')`

const disposalJoins = `FROM fa_disposals d
	LEFT JOIN fa_assets a ON a.id = d.asset_id
	LEFT JOIN fa_categories c ON c.id = a.category_id`

func scanDisposal(row pgx.Row) (*domain.Disposal, error) {
	d := &domain.Disposal{}
	err := row.Scan(
		&d.ID, &d.TenantID, &d.AssetID, &d.DisposalNo, &d.DisposalType, &d.DisposalDate,
		&d.AcquisitionCostSnapshot, &d.AccumulatedDepSnapshot, &d.BookValueSnapshot,
		&d.SaleAmount, &d.GainLoss,
		&d.BuyerName, &d.Reason,
		&d.JournalEntryID, &d.CreatedAt,
		&d.AssetNo, &d.AssetName, &d.CategoryName,
		&d.CategoryCostAccountCode, &d.CategoryAccDepAccCode,
	)
	if err != nil {
		return nil, err
	}
	d.AssetName = strings.TrimSpace(d.AssetName)
	return d, nil
}

func (r *DisposalRepo) Create(ctx context.Context, d *domain.Disposal) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_disposals (
			id, tenant_id, asset_id, disposal_no, disposal_type, disposal_date,
			acquisition_cost_snapshot, accumulated_dep_snapshot, book_value_snapshot,
			sale_amount, gain_loss,
			buyer_name, reason
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''),NULLIF($13,''))`,
		d.ID, d.TenantID, d.AssetID, d.DisposalNo, d.DisposalType, d.DisposalDate,
		d.AcquisitionCostSnapshot, d.AccumulatedDepSnapshot, d.BookValueSnapshot,
		d.SaleAmount, d.GainLoss,
		d.BuyerName, d.Reason,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("DISPOSAL_NO_TAKEN", "این شماره واگذاری قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DisposalRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Disposal, error) {
	d, err := scanDisposal(r.db.QueryRow(ctx,
		`SELECT `+disposalColumns+` `+disposalJoins+` WHERE d.tenant_id=$1 AND d.id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DISPOSAL_NOT_FOUND", "واگذاری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *DisposalRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.DisposalListFilter) ([]*domain.Disposal, int64, error) {
	args := []any{tenantID}
	conds := []string{"d.tenant_id=$1"}
	if filter.AssetID != nil {
		args = append(args, *filter.AssetID)
		conds = append(conds, "d.asset_id=$"+itoa(len(args)))
	}
	if filter.DisposalType != nil {
		args = append(args, *filter.DisposalType)
		conds = append(conds, "d.disposal_type=$"+itoa(len(args)))
	}
	if filter.StartDate != nil {
		args = append(args, *filter.StartDate)
		conds = append(conds, "d.disposal_date>=$"+itoa(len(args)))
	}
	if filter.EndDate != nil {
		args = append(args, *filter.EndDate)
		conds = append(conds, "d.disposal_date<=$"+itoa(len(args)))
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM fa_disposals d WHERE `+where, args...).Scan(&total); err != nil {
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
	q := `SELECT ` + disposalColumns + ` ` + disposalJoins + `
		WHERE ` + where + `
		ORDER BY d.disposal_date DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Disposal, 0)
	for rows.Next() {
		d, err := scanDisposal(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, total, nil
}

func (r *DisposalRepo) ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.Disposal, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+disposalColumns+` `+disposalJoins+`
		 WHERE d.tenant_id=$1 AND d.asset_id=$2
		 ORDER BY d.disposal_date DESC`,
		tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Disposal, 0)
	for rows.Next() {
		d, err := scanDisposal(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *DisposalRepo) SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE fa_disposals SET journal_entry_id=$3 WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, journalEntryID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DISPOSAL_NOT_FOUND", "واگذاری یافت نشد", 404)
	}
	return nil
}

func (r *DisposalRepo) NextDisposalNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(disposal_no FROM 5)::int), 0)
		FROM fa_disposals
		WHERE tenant_id=$1 AND disposal_no ~ '^DSP-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("DSP-%06d", maxNum+1), nil
}
