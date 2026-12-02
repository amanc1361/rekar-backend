ALTER TABLE product_storefront ADD COLUMN online_brand VARCHAR(100) NOT NULL DEFAULT '';
ALTER TABLE shop_orders ADD COLUMN shipping_carrier VARCHAR(30) NOT NULL DEFAULT '', ADD COLUMN shipping_tracking_code VARCHAR(100) NOT NULL DEFAULT '', ADD COLUMN shipped_at TIMESTAMPTZ, ADD COLUMN coupon_code VARCHAR(64) NOT NULL DEFAULT '', ADD COLUMN discount_amount NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK(discount_amount>=0);
ALTER TABLE shop_order_lines ADD COLUMN discount_amount NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK(discount_amount>=0);
CREATE TABLE storefront_growth_settings (
 tenant_id UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
 order_notifications BOOLEAN NOT NULL DEFAULT FALSE,
 stock_notifications BOOLEAN NOT NULL DEFAULT FALSE,
 cart_reminders BOOLEAN NOT NULL DEFAULT FALSE,
 analytics_enabled BOOLEAN NOT NULL DEFAULT FALSE,
 reminder_hours INT NOT NULL DEFAULT 24 CHECK(reminder_hours BETWEEN 1 AND 168),
 enabled_since TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE storefront_message_jobs (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 event_key TEXT NOT NULL, mobile VARCHAR(20) NOT NULL, message TEXT NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('order','return','stock','cart')),
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','sending','sent','failed','cancelled')),
 attempts INT NOT NULL DEFAULT 0, next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), locked_until TIMESTAMPTZ,
 last_error TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), sent_at TIMESTAMPTZ,
 UNIQUE(tenant_id,event_key)
);
CREATE INDEX storefront_message_jobs_due ON storefront_message_jobs(next_attempt_at) WHERE status IN ('pending','sending');
-- Reuse Rekar's existing coupon master; retain its date-based API while
-- supporting precise storefront campaign windows without a second registry.
ALTER TABLE discount_coupons ADD COLUMN storefront_starts_at TIMESTAMPTZ, ADD COLUMN storefront_ends_at TIMESTAMPTZ;
CREATE TABLE storefront_coupon_uses (
 order_id UUID PRIMARY KEY REFERENCES shop_orders(id) ON DELETE CASCADE,
 coupon_id UUID NOT NULL REFERENCES discount_coupons(id), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 mobile VARCHAR(20) NOT NULL, active BOOLEAN NOT NULL DEFAULT TRUE, discount_amount NUMERIC(20,2) NOT NULL CHECK(discount_amount>0)
);
CREATE INDEX storefront_coupon_uses_customer ON storefront_coupon_uses(coupon_id,mobile);
CREATE FUNCTION storefront_reserve_coupon() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' AND NEW.active THEN
  UPDATE discount_coupons SET current_usage_count=current_usage_count+1,updated_at=NOW() WHERE id=NEW.coupon_id AND tenant_id=NEW.tenant_id;
 ELSIF TG_OP='UPDATE' AND OLD.active AND NOT NEW.active THEN
  UPDATE discount_coupons SET current_usage_count=GREATEST(0,current_usage_count-1),updated_at=NOW() WHERE id=NEW.coupon_id AND tenant_id=NEW.tenant_id;
 ELSIF TG_OP='DELETE' AND OLD.active THEN
  UPDATE discount_coupons SET current_usage_count=GREATEST(0,current_usage_count-1),updated_at=NOW() WHERE id=OLD.coupon_id AND tenant_id=OLD.tenant_id;
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
END $$;
CREATE TRIGGER storefront_coupon_reservations AFTER INSERT OR UPDATE OF active OR DELETE ON storefront_coupon_uses FOR EACH ROW EXECUTE FUNCTION storefront_reserve_coupon();
CREATE FUNCTION storefront_release_coupon() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('cancelled','expired') THEN UPDATE storefront_coupon_uses SET active=FALSE WHERE order_id=NEW.id AND active; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER storefront_coupon_release AFTER UPDATE OF status ON shop_orders FOR EACH ROW EXECUTE FUNCTION storefront_release_coupon();
CREATE TABLE storefront_feedback (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE, mobile VARCHAR(20) NOT NULL, author VARCHAR(100) NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('review','question')), rating INT CHECK(rating BETWEEN 1 AND 5), body VARCHAR(2000) NOT NULL,
 verified_buyer BOOLEAN NOT NULL DEFAULT FALSE, status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
 reply VARCHAR(2000) NOT NULL DEFAULT '', reviewed_by UUID REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 CHECK((kind='review' AND rating IS NOT NULL AND verified_buyer) OR (kind='question' AND rating IS NULL))
);
CREATE UNIQUE INDEX storefront_review_customer ON storefront_feedback(tenant_id,product_id,mobile) WHERE kind='review';
CREATE INDEX storefront_feedback_public ON storefront_feedback(tenant_id,product_id,created_at DESC) WHERE status='approved';
CREATE TABLE storefront_stock_subscriptions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,mobile VARCHAR(20) NOT NULL,consented_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 notified_at TIMESTAMPTZ,last_checked_at TIMESTAMPTZ, UNIQUE(tenant_id,product_id,mobile)
);
CREATE TABLE storefront_customer_state (
 tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,mobile VARCHAR(20) NOT NULL,
 cart JSONB NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(cart)='array' AND jsonb_array_length(cart)<=100),
 favorites UUID[] NOT NULL DEFAULT '{}', reminder_consent BOOLEAN NOT NULL DEFAULT FALSE,
 revision BIGINT NOT NULL DEFAULT 1, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), cart_ordered_at TIMESTAMPTZ,
 PRIMARY KEY(tenant_id,mobile), CHECK(cardinality(favorites)<=100)
);
CREATE TABLE storefront_analytics_events (
 id UUID NOT NULL, tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 visitor_id UUID NOT NULL,event_type TEXT NOT NULL CHECK(event_type IN ('view','add_cart','checkout')),
 product_id UUID REFERENCES products(id) ON DELETE CASCADE,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(tenant_id,id)
);
CREATE INDEX storefront_analytics_period ON storefront_analytics_events(tenant_id,created_at,event_type);
ALTER TABLE storefront_return_requests ADD COLUMN lines JSONB NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(lines)='array'),
 ADD COLUMN return_id UUID REFERENCES sale_returns(id), ADD COLUMN refund_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
 ADD COLUMN refund_id UUID REFERENCES treasury_vouchers(id),ADD COLUMN refund_reference VARCHAR(150) NOT NULL DEFAULT '';
UPDATE storefront_return_requests r SET return_id=o.return_id,refund_amount=o.refund_amount,refund_id=o.refund_id,refund_reference=o.refund_reference
 FROM shop_orders o WHERE o.id=r.order_id AND r.status='approved' AND o.return_id IS NOT NULL;

CREATE FUNCTION storefront_queue_order_message() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE label TEXT;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM storefront_growth_settings WHERE tenant_id=NEW.tenant_id AND order_notifications) THEN RETURN NEW; END IF;
 IF TG_OP='UPDATE' AND NEW.status IS NOT DISTINCT FROM OLD.status AND NEW.shipping_tracking_code IS NOT DISTINCT FROM OLD.shipping_tracking_code THEN RETURN NEW; END IF;
 label := CASE NEW.status WHEN 'pending_payment' THEN 'در انتظار پرداخت' WHEN 'processing' THEN 'در حال آماده‌سازی' WHEN 'paid' THEN 'پرداخت تأیید شد' WHEN 'shipped' THEN 'ارسال شد' WHEN 'delivered' THEN 'تحویل شد' WHEN 'cancelled' THEN 'لغو شد' WHEN 'returned' THEN 'مرجوع شد' WHEN 'refunded' THEN 'بازپرداخت ثبت شد' ELSE NEW.status END;
 INSERT INTO storefront_message_jobs(tenant_id,event_key,mobile,message,kind)
 VALUES(NEW.tenant_id,'order:'||NEW.id||':'||NEW.status||':'||NEW.shipping_tracking_code,NEW.mobile,'سفارش '||NEW.order_number||': '||label||CASE WHEN NEW.shipping_tracking_code<>'' THEN '؛ کد رهگیری: '||NEW.shipping_tracking_code ELSE '' END,'order') ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER storefront_order_messages AFTER INSERT OR UPDATE OF status,shipping_tracking_code ON shop_orders FOR EACH ROW EXECUTE FUNCTION storefront_queue_order_message();
