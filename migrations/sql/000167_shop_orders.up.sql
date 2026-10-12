-- 000167_shop_orders
-- فروشگاه آنلاین روی ساختار جدید (docs/pos-rebuild.md فاز ۲): تنظیمات تجاری فروشگاه + سفارش بر پایه‌ی گونه‌ی کالا.
ALTER TABLE storefront_settings
    ADD COLUMN IF NOT EXISTS warehouse_id         UUID REFERENCES warehouses (id),
    ADD COLUMN IF NOT EXISTS price_list_id        UUID REFERENCES price_lists (id),
    ADD COLUMN IF NOT EXISTS bank_account_id      UUID REFERENCES cash_accounts (id),
    ADD COLUMN IF NOT EXISTS cod_cash_account_id  UUID REFERENCES cash_accounts (id),
    ADD COLUMN IF NOT EXISTS order_expiry_minutes INT NOT NULL DEFAULT 60;

CREATE TABLE IF NOT EXISTS shop_orders (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    order_number       BIGINT NOT NULL,
    status             VARCHAR(20) NOT NULL DEFAULT 'pending_payment'
                       CHECK (status IN ('pending_payment', 'paid', 'processing', 'shipped', 'delivered', 'cancelled', 'expired')),
    party_id           UUID REFERENCES parties (id),
    customer_name      VARCHAR(150) NOT NULL,
    mobile             VARCHAR(20) NOT NULL,
    email              VARCHAR(150) NOT NULL DEFAULT '',
    province           VARCHAR(80) NOT NULL DEFAULT '',
    city               VARCHAR(80) NOT NULL DEFAULT '',
    address            TEXT NOT NULL DEFAULT '',
    postal_code        VARCHAR(20) NOT NULL DEFAULT '',
    note               TEXT NOT NULL DEFAULT '',
    shipping_method_id UUID REFERENCES shipping_methods (id),
    shipping_name      VARCHAR(100) NOT NULL DEFAULT '',
    shipping_cost      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    subtotal           NUMERIC(20, 2) NOT NULL DEFAULT 0,
    total              NUMERIC(20, 2) NOT NULL DEFAULT 0,
    payment_method     VARCHAR(10) NOT NULL CHECK (payment_method IN ('online', 'cod')),
    paid_at            TIMESTAMPTZ,
    invoice_id         UUID,
    receipt_id         UUID,
    expires_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, order_number)
);
CREATE INDEX IF NOT EXISTS shop_orders_tenant_idx ON shop_orders (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS shop_orders_open_idx ON shop_orders (tenant_id, status) WHERE invoice_id IS NULL;

CREATE TABLE IF NOT EXISTS shop_order_lines (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    order_id   UUID NOT NULL REFERENCES shop_orders (id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants (id),
    item_name  VARCHAR(250) NOT NULL,
    quantity   NUMERIC(18, 3) NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(20, 2) NOT NULL,
    line_total NUMERIC(20, 2) NOT NULL
);
CREATE INDEX IF NOT EXISTS shop_order_lines_order_idx ON shop_order_lines (order_id);
CREATE INDEX IF NOT EXISTS shop_order_lines_variant_idx ON shop_order_lines (variant_id);
