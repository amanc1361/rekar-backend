package shop

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Reconciler repairs durable side effects when a process stops between two
// idempotent steps (gateway success -> invoice/receipt, return -> order link,
// treasury refund -> order state). It never initiates an external refund.
type Reconciler struct {
	svc      *Service
	interval time.Duration
	wg       sync.WaitGroup
}

func NewReconciler(svc *Service, interval time.Duration) *Reconciler {
	if interval <= 0 {
		interval = time.Minute
	}
	return &Reconciler{svc: svc, interval: interval}
}

func (r *Reconciler) Start(ctx context.Context) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.run(ctx)
	}()
}

func (r *Reconciler) Wait() { r.wg.Wait() }

func (r *Reconciler) run(ctx context.Context) {
	if err := r.RunOnce(ctx, 100); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("storefront order reconciliation failed", "error", err)
	}
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.RunOnce(ctx, 100); err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("storefront order reconciliation failed", "error", err)
			}
		}
	}
}

// RunOnce is safe on multiple application instances. All repaired operations
// use their original deterministic request IDs and the underlying services are
// idempotent.
func (r *Reconciler) RunOnce(ctx context.Context, limit int) error {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var all []error
	if err := r.reconcilePaidOrders(ctx, limit); err != nil {
		all = append(all, err)
	}
	if err := r.reconcileReturns(ctx, limit); err != nil {
		all = append(all, err)
	}
	if err := r.reconcileReturnRequests(ctx, limit); err != nil {
		all = append(all, err)
	}
	if err := r.svc.reconcileSelectedReturns(ctx, limit); err != nil {
		all = append(all, err)
	}
	if err := r.reconcileRefunds(ctx, limit); err != nil {
		all = append(all, err)
	}
	if err := r.svc.RunGrowth(ctx, limit); err != nil {
		all = append(all, err)
	}
	return errors.Join(all...)
}

func (r *Reconciler) reconcileReturnRequests(ctx context.Context, limit int) error {
	rows, err := r.svc.db.Query(ctx, `SELECT id,tenant_id,order_id,reviewed_by,reason
		FROM storefront_return_requests
		WHERE status='processing' AND reviewed_by IS NOT NULL AND jsonb_array_length(lines)=0
		ORDER BY updated_at LIMIT $1`, limit)
	if err != nil {
		return err
	}
	type item struct {
		id, tenant, order, reviewer uuid.UUID
		reason                      string
	}
	var items []item
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.id, &x.tenant, &x.order, &x.reviewer, &x.reason); err != nil {
			rows.Close()
			return err
		}
		items = append(items, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	var all []error
	for _, x := range items {
		if _, err := r.svc.ReturnOrder(ctx, x.tenant, x.reviewer, x.order, x.id, x.reason); err != nil {
			all = append(all, err)
			continue
		}
		if _, err := r.svc.db.Exec(ctx, `UPDATE storefront_return_requests SET status='approved',reviewed_at=NOW(),updated_at=NOW()
			WHERE id=$1 AND tenant_id=$2 AND status='processing'`, x.id, x.tenant); err != nil {
			all = append(all, err)
		}
	}
	return errors.Join(all...)
}

func (r *Reconciler) reconcilePaidOrders(ctx context.Context, limit int) error {
	rows, err := r.svc.db.Query(ctx, `SELECT DISTINCT o.tenant_id,o.id,COALESCE(NULLIF(p.provider_ref_id,''),p.provider_authority,'')
		FROM shop_orders o JOIN payment_transactions p ON p.tenant_id=o.tenant_id AND p.order_id=o.id
		WHERE p.status='succeeded' AND o.payment_method='online' AND o.status NOT IN ('cancelled','returned','refunded')
		  AND (o.status IN ('pending_payment','expired') OR o.invoice_id IS NULL OR o.receipt_id IS NULL)
		ORDER BY o.id LIMIT $1`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		tenant, order uuid.UUID
		reference     string
	}
	var items []item
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.tenant, &x.order, &x.reference); err != nil {
			return err
		}
		items = append(items, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var all []error
	for _, x := range items {
		if _, err := r.svc.MarkPaid(ctx, x.tenant, x.order, x.reference); err != nil {
			all = append(all, err)
		}
	}
	return errors.Join(all...)
}

func (r *Reconciler) reconcileReturns(ctx context.Context, limit int) error {
	// Only a complete return is attached automatically. A partial return must
	// not change the whole order to returned/refund-pending.
	_, err := r.svc.db.Exec(ctx, `WITH candidates AS (
		SELECT o.id order_id,(array_agg(r.id ORDER BY r.created_at DESC))[1] return_id,SUM(r.final_amount) final_amount
		FROM shop_orders o JOIN sale_returns r ON r.tenant_id=o.tenant_id AND r.original_invoice_id=o.invoice_id
		WHERE o.return_id IS NULL AND o.invoice_id IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM storefront_return_requests cr WHERE cr.order_id=o.id AND jsonb_array_length(cr.lines)>0 AND cr.return_id IS NOT NULL)
		  AND NOT EXISTS (
			SELECT 1 FROM sale_invoice_lines l
			WHERE l.invoice_id=o.invoice_id AND l.line_type='goods'
			  AND COALESCE((SELECT SUM(rl.quantity) FROM sale_return_lines rl JOIN sale_returns rr ON rr.id=rl.return_id
			                WHERE rl.original_line_id=l.id),0) < l.quantity)
		GROUP BY o.id
		ORDER BY o.id LIMIT $1)
		UPDATE shop_orders o SET return_id=c.return_id,refund_status='pending',refund_amount=c.final_amount,status='returned',updated_at=NOW()
		FROM candidates c WHERE o.id=c.order_id AND o.return_id IS NULL`, limit)
	return err
}

func (r *Reconciler) reconcileRefunds(ctx context.Context, limit int) error {
	// Scan pending orders in pages: a refund without a posted voucher must not
	// consume the repair budget and starve completed refunds behind it.
	type item struct {
		tenant, order uuid.UUID
		updated       time.Time
	}
	var cursorID uuid.UUID
	var cursorTime time.Time
	repaired := 0
	for repaired < limit {
		rows, err := r.svc.db.Query(ctx, `SELECT tenant_id,id,updated_at FROM shop_orders
			WHERE refund_status='pending' AND refund_id IS NULL
			AND ($2::uuid='00000000-0000-0000-0000-000000000000' OR (updated_at,id)>($3,$2))
			ORDER BY updated_at,id LIMIT $1`, limit, cursorID, cursorTime)
		if err != nil {
			return err
		}
		var items []item
		for rows.Next() {
			var x item
			if err := rows.Scan(&x.tenant, &x.order, &x.updated); err != nil {
				rows.Close()
				return err
			}
			items = append(items, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		for _, x := range items {
			cursorID, cursorTime = x.order, x.updated
			requestID := uuid.NewSHA1(x.order, []byte("shop-refund"))
			result, err := r.svc.db.Exec(ctx, `UPDATE shop_orders o SET refund_id=v.id,refund_status='completed',refund_reference=COALESCE(l.reference,''),
				status='refunded',updated_at=NOW()
				FROM treasury_vouchers v LEFT JOIN treasury_voucher_lines l ON l.voucher_id=v.id AND l.line_no=1
				WHERE o.id=$1 AND o.tenant_id=$2 AND o.refund_status='pending' AND o.refund_id IS NULL
				  AND v.tenant_id=o.tenant_id AND v.client_request_id=$3 AND v.kind='payment' AND v.status='posted'`, x.order, x.tenant, requestID)
			if err != nil {
				return err
			}
			repaired += int(result.RowsAffected())
			if repaired >= limit {
				return nil
			}
		}
		if len(items) < limit {
			return nil
		}
	}
	return nil
}
