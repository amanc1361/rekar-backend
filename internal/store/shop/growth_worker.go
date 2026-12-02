package shop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CustomerMessenger interface {
	SendSMS(context.Context, uuid.UUID, uuid.UUID, string, string, string) error
}

func (s *Service) SetCustomerMessenger(sender CustomerMessenger) { s.messenger = sender }

// A durable unique event key prevents normal replay/backfill duplication. An SMS
// provider timeout can still mean delivered-without-ack; delivery is at least once.
func (s *Service) RunGrowth(ctx context.Context, limit int) error {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	var all []error
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET status='expired',updated_at=NOW() WHERE id IN (SELECT id FROM shop_orders WHERE status='pending_payment' AND expires_at<NOW() ORDER BY expires_at LIMIT $1)`, limit); err != nil {
		all = append(all, err)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO storefront_message_jobs(tenant_id,event_key,mobile,message,kind)
 SELECT o.tenant_id,'order:'||o.id||':'||o.status||':'||o.shipping_tracking_code,o.mobile,
 'سفارش '||o.order_number||': '||CASE o.status WHEN 'pending_payment' THEN 'در انتظار پرداخت' WHEN 'processing' THEN 'در حال آماده‌سازی' WHEN 'paid' THEN 'پرداخت تأیید شد' WHEN 'shipped' THEN 'ارسال شد' WHEN 'delivered' THEN 'تحویل شد' WHEN 'returned' THEN 'مرجوع شد' WHEN 'refunded' THEN 'بازپرداخت ثبت شد' WHEN 'cancelled' THEN 'لغو شد' ELSE o.status END||CASE WHEN o.shipping_tracking_code<>'' THEN '؛ کد رهگیری: '||o.shipping_tracking_code ELSE '' END,'order'
 FROM shop_orders o JOIN storefront_growth_settings g ON g.tenant_id=o.tenant_id AND g.order_notifications
 WHERE o.updated_at>=g.enabled_since AND NOT EXISTS(SELECT 1 FROM storefront_message_jobs j WHERE j.tenant_id=o.tenant_id AND j.event_key='order:'||o.id||':'||o.status||':'||o.shipping_tracking_code) ORDER BY o.updated_at LIMIT $1 ON CONFLICT DO NOTHING`, limit); err != nil {
		all = append(all, err)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO storefront_message_jobs(tenant_id,event_key,mobile,message,kind)
 SELECT r.tenant_id,'return:'||r.id||':'||r.status,o.mobile,'درخواست مرجوعی سفارش '||o.order_number||CASE r.status WHEN 'approved' THEN ': تأیید شد' ELSE ': رد شد' END,'return'
 FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id JOIN storefront_growth_settings g ON g.tenant_id=r.tenant_id AND g.order_notifications
 WHERE r.status IN ('approved','rejected') AND r.reviewed_at>=g.enabled_since AND NOT EXISTS(SELECT 1 FROM storefront_message_jobs j WHERE j.tenant_id=r.tenant_id AND j.event_key='return:'||r.id||':'||r.status)
 ORDER BY r.reviewed_at LIMIT $1 ON CONFLICT DO NOTHING`, limit); err != nil {
		all = append(all, err)
	}
	if err := s.enqueueStockNotifications(ctx, limit); err != nil {
		all = append(all, err)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO storefront_message_jobs(tenant_id,event_key,mobile,message,kind)
 SELECT c.tenant_id,'cart:'||c.mobile||':'||EXTRACT(EPOCH FROM c.updated_at)::text,c.mobile,'سبد خرید شما محفوظ است. برای ادامه خرید وارد حساب خود در فروشگاه شوید.','cart'
 FROM storefront_customer_state c JOIN storefront_growth_settings g ON g.tenant_id=c.tenant_id AND g.cart_reminders
 WHERE c.reminder_consent AND jsonb_array_length(c.cart)>0 AND c.updated_at<NOW()-g.reminder_hours*INTERVAL '1 hour'
 AND (c.cart_ordered_at IS NULL OR c.cart_ordered_at<c.updated_at)
 AND NOT EXISTS(SELECT 1 FROM shop_orders o WHERE o.tenant_id=c.tenant_id AND o.mobile=c.mobile AND o.created_at>=c.updated_at)
 AND NOT EXISTS(SELECT 1 FROM storefront_message_jobs j WHERE j.tenant_id=c.tenant_id AND j.event_key='cart:'||c.mobile||':'||EXTRACT(EPOCH FROM c.updated_at)::text)
 ORDER BY c.updated_at LIMIT $1 ON CONFLICT DO NOTHING`, limit); err != nil {
		all = append(all, err)
	}
	if s.messenger != nil {
		for i := 0; i < limit; i++ {
			worked, err := s.dispatchCustomerMessage(ctx)
			if err != nil {
				all = append(all, err)
			}
			if !worked {
				break
			}
		}
	}
	_, err := s.db.Exec(ctx, `DELETE FROM storefront_analytics_events WHERE created_at<NOW()-INTERVAL '90 days'`)
	if err != nil {
		all = append(all, err)
	}
	return errors.Join(all...)
}
func (s *Service) enqueueStockNotifications(ctx context.Context, limit int) error {
	rows, err := s.db.Query(ctx, `SELECT x.id,x.tenant_id,t.subdomain,x.product_id,x.mobile,x.consented_at FROM storefront_stock_subscriptions x
 JOIN tenants t ON t.id=x.tenant_id JOIN storefront_growth_settings g ON g.tenant_id=x.tenant_id AND g.stock_notifications
 WHERE x.notified_at IS NULL AND NOT EXISTS(SELECT 1 FROM storefront_message_jobs j WHERE j.tenant_id=x.tenant_id AND j.event_key='stock:'||x.id||':'||EXTRACT(EPOCH FROM x.consented_at)::text)
 ORDER BY x.last_checked_at NULLS FIRST,x.consented_at LIMIT $1`, limit)
	if err != nil {
		return err
	}
	type subscription struct {
		id, tenant, product uuid.UUID
		sub, mobile         string
		at                  time.Time
	}
	var items []subscription
	for rows.Next() {
		var x subscription
		if err := rows.Scan(&x.id, &x.tenant, &x.sub, &x.product, &x.mobile, &x.at); err != nil {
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
	for _, x := range items {
		if _, err := s.db.Exec(ctx, `UPDATE storefront_stock_subscriptions SET last_checked_at=NOW() WHERE id=$1`, x.id); err != nil {
			return err
		}
		p, err := s.Product(ctx, x.sub, x.product)
		if err != nil {
			continue
		}
		available := false
		for _, v := range p.Variants {
			if v.Available.IsPositive() && v.Price != nil && v.Price.IsPositive() {
				available = true
			}
		}
		if !available {
			continue
		}
		_, err = s.db.Exec(ctx, `INSERT INTO storefront_message_jobs(tenant_id,event_key,mobile,message,kind)
  SELECT tenant_id,'stock:'||id||':'||EXTRACT(EPOCH FROM consented_at)::text,mobile,$2,'stock' FROM storefront_stock_subscriptions WHERE id=$1 ON CONFLICT DO NOTHING`, x.id, fmt.Sprintf("کالای «%s» دوباره موجود شد؛ موجودی هنگام خرید بررسی می‌شود.", p.Title))
		if err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) dispatchCustomerMessage(ctx context.Context) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id, tenant uuid.UUID
	var mobile, message, kind, key string
	var attempts int
	err = tx.QueryRow(ctx, `SELECT id,tenant_id,mobile,message,kind,event_key,attempts FROM storefront_message_jobs WHERE
 ((status='pending' AND next_attempt_at<=NOW()) OR (status='sending' AND locked_until<NOW())) ORDER BY next_attempt_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &tenant, &mobile, &message, &kind, &key, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var enabled bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_growth_settings WHERE tenant_id=$1 AND
 CASE $2 WHEN 'order' THEN order_notifications WHEN 'return' THEN order_notifications WHEN 'stock' THEN stock_notifications WHEN 'cart' THEN cart_reminders ELSE FALSE END)`, tenant, kind).Scan(&enabled)
	if err != nil {
		return false, err
	}
	if kind == "cart" && enabled {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_customer_state c WHERE tenant_id=$1 AND mobile=$2 AND reminder_consent AND jsonb_array_length(cart)>0 AND 'cart:'||c.mobile||':'||EXTRACT(EPOCH FROM c.updated_at)::text=$3
 AND NOT EXISTS(SELECT 1 FROM shop_orders o WHERE o.tenant_id=c.tenant_id AND o.mobile=c.mobile AND o.created_at>=c.updated_at))`, tenant, mobile, key).Scan(&enabled)
		if err != nil {
			return false, err
		}
	}
	if kind == "stock" && enabled {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_stock_subscriptions x WHERE tenant_id=$1 AND mobile=$2 AND notified_at IS NULL AND 'stock:'||id||':'||EXTRACT(EPOCH FROM consented_at)::text=$3)`, tenant, mobile, key).Scan(&enabled)
		if err != nil {
			return false, err
		}
	}
	if !enabled {
		_, err = tx.Exec(ctx, `UPDATE storefront_message_jobs SET status='cancelled' WHERE id=$1`, id)
		if err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `UPDATE storefront_message_jobs SET status='sending',attempts=attempts+1,locked_until=NOW()+INTERVAL '2 minutes' WHERE id=$1`, id)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err = s.messenger.SendSMS(sendCtx, tenant, s.ownerUser(ctx, tenant), mobile, message, "storefront_"+kind)
	if err != nil {
		status := "pending"
		if attempts+1 >= 5 {
			status = "failed"
		}
		_, saveErr := s.db.Exec(ctx, `UPDATE storefront_message_jobs SET status=$2,last_error='ارسال پیامک ناموفق بود؛ تنظیمات پیام‌رسانی را بررسی کنید',locked_until=NULL,next_attempt_at=NOW()+$3*INTERVAL '1 minute' WHERE id=$1 AND status='sending'`, id, status, (attempts+1)*(attempts+1))
		return true, saveErr
	}
	_, err = s.db.Exec(ctx, `UPDATE storefront_message_jobs SET status='sent',sent_at=NOW(),locked_until=NULL,last_error='' WHERE id=$1 AND status='sending'`, id)
	if err == nil && kind == "stock" {
		_, err = s.db.Exec(ctx, `UPDATE storefront_stock_subscriptions SET notified_at=NOW() WHERE tenant_id=$1 AND 'stock:'||id||':'||EXTRACT(EPOCH FROM consented_at)::text=$2`, tenant, key)
	}
	return true, err
}
