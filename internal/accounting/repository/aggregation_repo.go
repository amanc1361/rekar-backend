package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type aggregationRepo struct{ db journalDB }

func NewAggregationRepo(db *pgxpool.Pool) domain.AggregationRepository {
	return &aggregationRepo{db: db}
}

// CreateAggregation سند ادغامی + لینک‌ها در یک transaction
func (r *aggregationRepo) CreateAggregation(
	ctx context.Context,
	aggEntryID uuid.UUID,
	sourceIDs []uuid.UUID,
	periodType, periodKey string,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tenantID, fyID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT tenant_id,fiscal_year_id FROM journal_entries WHERE id=$1`, aggEntryID).Scan(&tenantID, &fyID); err != nil {
		return err
	}
	var status string
	rows, err := tx.Query(ctx, `SELECT status::text FROM journal_entries WHERE id=ANY($1) AND tenant_id=$2 AND fiscal_year_id=$3 AND deleted_at IS NULL ORDER BY id FOR UPDATE`, sourceIDs, tenantID, fyID)
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			rows.Close()
			return err
		}
		count++
		if status == "" {
			status = st
		} else if status != st {
			rows.Close()
			return apperror.New("MIXED_ENTRY_STATUS", "اسناد انتخاب‌شده باید هم‌وضعیت باشند", 400)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if count != len(sourceIDs) || count < 2 {
		return apperror.New("AGGREGATION_CHANGED", "اسناد انتخاب‌شده تغییر کرده‌اند؛ فهرست را تازه کنید", 409)
	}
	var by uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT created_by FROM journal_entries WHERE id=$1`, aggEntryID).Scan(&by); err != nil {
		return err
	}
	jr := &journalRepo{db: tx}
	if status == "temp" || status == "final" {
		if err := jr.PromoteToTemp(ctx, tenantID, aggEntryID, by); err != nil {
			return err
		}
	}
	if status == "final" {
		if err := jr.PostFinal(ctx, tenantID, aggEntryID, by); err != nil {
			return err
		}
	}
	for _, srcID := range sourceIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO journal_aggregations
				(aggregate_entry_id, source_entry_id, period_type, period_key)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (aggregate_entry_id, source_entry_id) DO NOTHING`,
			aggEntryID, srcID, periodType, periodKey)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE journal_entries SET deleted_at=NOW(),deleted_by=$2,delete_reason='ادغام اسناد',merged_into_entry_id=$1,updated_at=NOW()
 WHERE id=ANY($3) AND tenant_id=$4`, aggEntryID, by, sourceIDs, tenantID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO accounting_audit_log(tenant_id,entity_type,entity_id,action,user_id,note) VALUES ($1,'journal_entry',$2,'aggregate',$3,$4)`, tenantID, aggEntryID, by, "Replaced source entries"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *aggregationRepo) GetSourceEntries(ctx context.Context, aggEntryID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx,
		`SELECT source_entry_id FROM journal_aggregations WHERE aggregate_entry_id=$1`,
		aggEntryID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, id)
	}
	return results, rows.Err()
}

func (r *aggregationRepo) IsAlreadyAggregated(ctx context.Context, sourceID uuid.UUID) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM journal_aggregations WHERE source_entry_id=$1 LIMIT 1`,
		sourceID).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n > 0, nil
}
