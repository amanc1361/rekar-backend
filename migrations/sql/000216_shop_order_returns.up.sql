ALTER TABLE shop_orders DROP CONSTRAINT IF EXISTS shop_orders_status_check;
ALTER TABLE shop_orders ADD CONSTRAINT shop_orders_status_check
    CHECK (status IN ('pending_payment', 'paid', 'processing', 'shipped', 'delivered', 'cancelled', 'expired', 'returned', 'refunded'));

ALTER TABLE shop_orders
    ADD COLUMN IF NOT EXISTS return_id UUID REFERENCES sale_returns(id),
    ADD COLUMN IF NOT EXISTS refund_id UUID REFERENCES treasury_vouchers(id),
    ADD COLUMN IF NOT EXISTS refund_status VARCHAR(20) NOT NULL DEFAULT 'none'
        CHECK (refund_status IN ('none', 'pending', 'completed')),
    ADD COLUMN IF NOT EXISTS refund_amount NUMERIC(20, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refund_reference VARCHAR(150) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS shop_orders_return_uq ON shop_orders(return_id) WHERE return_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS shop_orders_refund_uq ON shop_orders(refund_id) WHERE refund_id IS NOT NULL;

