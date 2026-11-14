DROP INDEX IF EXISTS shop_orders_refund_uq;
DROP INDEX IF EXISTS shop_orders_return_uq;

UPDATE shop_orders SET status='delivered' WHERE status IN ('returned', 'refunded');

ALTER TABLE shop_orders
    DROP COLUMN IF EXISTS refund_reference,
    DROP COLUMN IF EXISTS refund_amount,
    DROP COLUMN IF EXISTS refund_status,
    DROP COLUMN IF EXISTS refund_id,
    DROP COLUMN IF EXISTS return_id;

ALTER TABLE shop_orders DROP CONSTRAINT IF EXISTS shop_orders_status_check;
ALTER TABLE shop_orders ADD CONSTRAINT shop_orders_status_check
    CHECK (status IN ('pending_payment', 'paid', 'processing', 'shipped', 'delivered', 'cancelled', 'expired'));

