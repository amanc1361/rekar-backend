-- ════════════════════════════════════════════════════════════════════
-- 000056 — انبارگردانی (شمارش فیزیکی موجودی)
-- ════════════════════════════════════════════════════════════════════
-- یک جلسه‌ی انبارگردانی شامل چند سطر شمارش است؛ هر سطر موجودی سیستمی و
-- موجودی شمارش‌شده را نگه می‌دارد و اختلاف (مغایرت) محاسبه می‌شود.
-- پس از نهایی‌سازی، اسناد تعدیل (adjustment_in / adjustment_out) خودکار ساخته می‌شوند.

DO $$ BEGIN
  CREATE TYPE stock_count_status AS ENUM ('draft', 'counting', 'completed', 'cancelled');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS stock_counts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    warehouse_id    UUID NOT NULL REFERENCES warehouses(id),
    count_number    TEXT NOT NULL,
    count_date      DATE NOT NULL DEFAULT CURRENT_DATE,
    status          stock_count_status NOT NULL DEFAULT 'draft',
    description     TEXT NOT NULL DEFAULT '',
    -- سند تعدیل ورودی/خروجی که هنگام نهایی‌سازی ساخته می‌شود (برای ردیابی)
    adjustment_in_doc_id   UUID REFERENCES inventory_documents(id),
    adjustment_out_doc_id  UUID REFERENCES inventory_documents(id),
    created_by      UUID REFERENCES users(id),
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, count_number)
);
CREATE INDEX IF NOT EXISTS idx_stock_counts_tenant ON stock_counts(tenant_id, status);

CREATE TABLE IF NOT EXISTS stock_count_lines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    count_id        UUID NOT NULL REFERENCES stock_counts(id) ON DELETE CASCADE,
    product_id      UUID NOT NULL REFERENCES products(id),
    system_quantity   NUMERIC(20,4) NOT NULL DEFAULT 0,  -- موجودی سیستم در لحظه‌ی شروع
    counted_quantity  NUMERIC(20,4),                     -- موجودی شمارش‌شده (NULL = هنوز شمرده نشده)
    unit_cost         NUMERIC(20,4) NOT NULL DEFAULT 0,
    note            TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (count_id, product_id)
);
CREATE INDEX IF NOT EXISTS idx_stock_count_lines_count ON stock_count_lines(count_id);
