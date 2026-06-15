-- ════════════════════════════════════════════════════════════════════
-- 000055 — ردیابی بچ/سری ساخت، تاریخ انقضا، و شماره سریال
-- ════════════════════════════════════════════════════════════════════
-- برای بازار دارو، مواد غذایی، آرایشی‌بهداشتی (batch + expiry) و
-- کالاهای گارانتی‌دار مثل موبایل و لوازم خانگی (serial).

-- نوع ردیابی کالا
DO $$ BEGIN
  CREATE TYPE product_tracking_mode AS ENUM ('none', 'batch', 'serial');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

ALTER TABLE products
  ADD COLUMN IF NOT EXISTS tracking_mode product_tracking_mode NOT NULL DEFAULT 'none';

-- ── بچ/سری ساخت ──────────────────────────────────────────────────
-- هر بچ به یک کالا تعلق دارد و موجودی خود را به تفکیک انبار دارد.
CREATE TABLE IF NOT EXISTS inventory_batches (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id        UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    warehouse_id      UUID NOT NULL REFERENCES warehouses(id),
    batch_number      TEXT NOT NULL,            -- شماره بچ/سری ساخت
    manufacture_date  DATE,                     -- تاریخ تولید
    expiry_date       DATE,                     -- تاریخ انقضا
    quantity          NUMERIC(20,4) NOT NULL DEFAULT 0,  -- موجودی فعلی این بچ در این انبار
    unit_cost         NUMERIC(20,4) NOT NULL DEFAULT 0,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, product_id, warehouse_id, batch_number)
);
CREATE INDEX IF NOT EXISTS idx_batches_product ON inventory_batches(tenant_id, product_id, warehouse_id);
CREATE INDEX IF NOT EXISTS idx_batches_expiry ON inventory_batches(tenant_id, expiry_date) WHERE expiry_date IS NOT NULL;

-- ── شماره سریال ──────────────────────────────────────────────────
-- هر سریال یک واحد یکتاست با وضعیت چرخه‌ی عمر.
DO $$ BEGIN
  CREATE TYPE serial_status AS ENUM ('in_stock', 'sold', 'returned', 'defective', 'reserved');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS inventory_serials (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id      UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    warehouse_id    UUID REFERENCES warehouses(id),   -- محل فعلی (NULL اگر فروخته شده)
    serial_number   TEXT NOT NULL,
    status          serial_status NOT NULL DEFAULT 'in_stock',
    batch_id        UUID REFERENCES inventory_batches(id), -- اختیاری: سریال داخل یک بچ
    unit_cost       NUMERIC(20,4) NOT NULL DEFAULT 0,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sold_at         TIMESTAMPTZ,
    note            TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, product_id, serial_number)
);
CREATE INDEX IF NOT EXISTS idx_serials_product ON inventory_serials(tenant_id, product_id, status);
CREATE INDEX IF NOT EXISTS idx_serials_number ON inventory_serials(tenant_id, serial_number);

-- ── ارجاع حرکت انبار به بچ ────────────────────────────────────────
ALTER TABLE stock_movements
  ADD COLUMN IF NOT EXISTS batch_id UUID REFERENCES inventory_batches(id);
