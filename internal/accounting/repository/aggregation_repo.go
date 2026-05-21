package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type aggregationRepo struct{ db *pgxpool.Pool }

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
	return results, nil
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
