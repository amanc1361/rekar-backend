package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// All source reads, creation, references and removal share a serializable snapshot.
func (r *aggregationRepo) WithTransaction(ctx context.Context, tenantID, fyID uuid.UUID, run func(domain.JournalRepository, domain.AggregationRepository) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL SERIALIZABLE`); err != nil {
		return err
	}
	var status string
	if err = tx.QueryRow(ctx, `SELECT status::text FROM fiscal_years WHERE id=$1 AND tenant_id=$2 FOR SHARE`, fyID, tenantID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("FISCAL_YEAR_NOT_FOUND", "دوره مالی یافت نشد", 404)
		}
		return err
	}
	if status != "open" {
		return apperror.New("FISCAL_YEAR_CLOSED", "ادغام و بازگردانی فقط در دوره مالی باز انجام می‌شود", 409)
	}
	if err = run(&journalRepo{db: tx}, &aggregationRepo{db: tx}); err == nil {
		err = tx.Commit(ctx)
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && (pe.Code == "40001" || pe.Code == "40P01") {
		return apperror.New("AGGREGATION_CONFLICT", "اسناد هم‌زمان تغییر کرده‌اند؛ فهرست را تازه کنید و دوباره تلاش کنید", 409)
	}
	return err
}

func (r *aggregationRepo) UndoAggregation(ctx context.Context, tenantID, entryID, userID uuid.UUID) (int, error) {
	var fyID uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT fiscal_year_id FROM journal_entries WHERE id=$1 AND tenant_id=$2`, entryID, tenantID).Scan(&fyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperror.New("ENTRY_NOT_FOUND", "سند یافت نشد", 404)
	}
	if err != nil {
		return 0, err
	}
	restored := 0
	err = r.WithTransaction(ctx, tenantID, fyID, func(j domain.JournalRepository, a domain.AggregationRepository) error {
		tx := a.(*aggregationRepo).db.(pgx.Tx)
		var source string
		var deleted, reversed bool
		if err := tx.QueryRow(ctx, `SELECT source::text,deleted_at IS NOT NULL,aggregation_reversed_at IS NOT NULL FROM journal_entries WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, entryID, tenantID).Scan(&source, &deleted, &reversed); err != nil {
			return err
		}
		if source != "aggregated" || deleted || reversed {
			return apperror.New("AGGREGATION_NOT_ACTIVE", "این سند ادغام فعال ندارد", 409)
		}
		ids, err := a.GetSourceEntries(ctx, entryID)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return apperror.New("AGGREGATION_NOT_ACTIVE", "اسناد مرجع این ادغام یافت نشدند", 409)
		}
		rows, err := tx.Query(ctx, `SELECT id FROM journal_entries WHERE id=ANY($1) AND tenant_id=$2 AND fiscal_year_id=$3
   AND ((merged_into_entry_id=$4 AND deleted_at IS NOT NULL) OR (merged_into_entry_id IS NULL AND deleted_at IS NULL)) ORDER BY id FOR UPDATE`, ids, tenantID, fyID, entryID)
		if err != nil {
			return err
		}
		count := 0
		for rows.Next() {
			count++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if count != len(ids) {
			return apperror.New("SOURCE_ENTRY_CHANGED", "وضعیت اسناد مرجع تغییر کرده است؛ بازگردانی انجام نشد", 409)
		}
		// Retire the summary before restoring originals, keeping balances unchanged.
		if _, err := tx.Exec(ctx, `UPDATE journal_entries SET deleted_at=NOW(),deleted_by=$3,delete_reason='بازگردانی ادغام',aggregation_reversed_at=NOW(),updated_at=NOW(),updated_by=$3 WHERE id=$1 AND tenant_id=$2`, entryID, tenantID, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE journal_entries SET deleted_at=NULL,deleted_by=NULL,delete_reason=NULL,merged_into_entry_id=NULL,updated_at=NOW(),updated_by=$3
   WHERE id=ANY($1) AND tenant_id=$2 AND merged_into_entry_id=$4`, ids, tenantID, userID, entryID); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return apperror.New("RESTORE_NUMBER_CONFLICT", "شماره یا مدرک مبدأ یکی از اسناد قبلی اکنون استفاده شده است؛ بازگردانی انجام نشد", 409)
			}
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM journal_aggregations WHERE aggregate_entry_id=$1`, entryID); err != nil {
			return err
		}
		// Audit is transactional with the replacement.
		_, err = tx.Exec(ctx, `INSERT INTO accounting_audit_log (tenant_id,entity_type,entity_id,action,user_id,note) VALUES ($1,'journal_entry',$2,'unaggregate',$3,$4)`, tenantID, entryID, userID, fmt.Sprintf("Restored %d source entries: %v", len(ids), ids))
		restored = len(ids)
		return err
	})
	return restored, err
}
