package moadian

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Reconciler periodically closes the asynchronous API v2 loop. It only picks
// already submitted rows, is safe to run on multiple instances (the normal
// inquiry update is idempotent), and never resends an invoice.
type Reconciler struct {
	q        *Queue
	interval time.Duration
}

func NewReconciler(q *Queue, interval time.Duration) *Reconciler {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	return &Reconciler{q: q, interval: interval}
}

func (r *Reconciler) RunOnce(ctx context.Context, limit int) error {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.q.db.Query(ctx, `SELECT tenant_id,id FROM tax_submissions
		WHERE ((status='submitted' AND submitted_at < NOW()-INTERVAL '1 minute')
		       OR (status='sending' AND official_uid IS NOT NULL AND updated_at < NOW()-INTERVAL '5 minutes'))
		  AND (last_inquiry_at IS NULL OR last_inquiry_at < NOW()-INTERVAL '5 minutes')
		ORDER BY COALESCE(last_inquiry_at,submitted_at) LIMIT $1`, limit)
	if err != nil {
		return err
	}
	byTenant := map[uuid.UUID][]uuid.UUID{}
	for rows.Next() {
		var tenantID, id uuid.UUID
		if err := rows.Scan(&tenantID, &id); err != nil {
			rows.Close()
			return err
		}
		byTenant[tenantID] = append(byTenant[tenantID], id)
	}
	rows.Close()
	for tenantID, ids := range byTenant {
		_, _ = r.q.Inquire(ctx, tenantID, uuid.Nil, ids) // خطای یک شرکت مانع بقیه نمی شود
	}
	return rows.Err()
}

func (r *Reconciler) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = r.RunOnce(ctx, 100)
			}
		}
	}()
}
