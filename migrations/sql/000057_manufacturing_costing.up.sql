-- ════════════════════════════════════════════════════════════════════
-- 000057 — بهای تمام‌شده‌ی واقعی تولید: سربار، دستمزد، روش تخصیص، ضایعات
-- ════════════════════════════════════════════════════════════════════
-- این migration ماژول تولید را از «بهای تخمینی» به «بهای تمام‌شده‌ی واقعی»
-- ارتقا می‌دهد: افزودن هزینه‌های سربار و دستمزد به سفارش، انتخاب روش تخصیص،
-- و انتخاب نحوه‌ی لحاظ ضایعات per سفارش.

-- ── ۱) روش‌های تخصیص و ضایعات (enum) ──────────────────────────────
DO $$ BEGIN
  CREATE TYPE cost_alloc_method AS ENUM ('by_quantity', 'by_actual_materials');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

DO $$ BEGIN
  CREATE TYPE scrap_cost_method AS ENUM ('absorb', 'separate');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- absorb   = هزینه‌ی ضایعات روی محصول سالم سرشکن می‌شود
-- separate = هزینه‌ی ضایعات به حساب ضایعات منتقل می‌شود

-- ── ۲) فیلدهای جدید روی سفارش تولید ───────────────────────────────
ALTER TABLE production_orders
  ADD COLUMN IF NOT EXISTS cost_alloc_method cost_alloc_method NOT NULL DEFAULT 'by_actual_materials',
  ADD COLUMN IF NOT EXISTS scrap_method      scrap_cost_method NOT NULL DEFAULT 'absorb',
  ADD COLUMN IF NOT EXISTS overhead_cost     NUMERIC(20,2) NOT NULL DEFAULT 0,  -- جمع سربار اعمال‌شده
  ADD COLUMN IF NOT EXISTS labor_cost        NUMERIC(20,2) NOT NULL DEFAULT 0,  -- جمع دستمزد اعمال‌شده
  ADD COLUMN IF NOT EXISTS total_cost        NUMERIC(20,2) NOT NULL DEFAULT 0;  -- مواد + سربار + دستمزد

-- ── ۳) ردیف‌های هزینه‌ی اضافی سفارش (سربار/دستمزد دستی) ────────────
DO $$ BEGIN
  CREATE TYPE prod_cost_type AS ENUM ('overhead', 'labor');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS production_order_costs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    production_order_id UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    cost_type           prod_cost_type NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    amount              NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- حساب هزینه‌ی منبع (اعتبار این حساب هنگام رسید): مثلاً حقوق پرداختنی یا سربار جذب‌شده
    source_account_id   UUID REFERENCES ledger_accounts(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (production_order_id, id)
);
CREATE INDEX IF NOT EXISTS idx_prod_order_costs_order ON production_order_costs(production_order_id);

-- ── ۴) تنظیمات تولید (نرخ‌های پیش‌فرض + حساب‌ها) ───────────────────
CREATE TABLE IF NOT EXISTS manufacturing_settings (
    tenant_id                  UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    -- نرخ پیش‌فرض سربار: درصدی از هزینه‌ی مواد
    default_overhead_percent   NUMERIC(8,4) NOT NULL DEFAULT 0,
    -- نرخ پیش‌فرض دستمزد: مبلغ ثابت به ازای هر واحد تولید
    default_labor_per_unit     NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- حساب‌های پیش‌فرض برای اعتبار سربار/دستمزد در سند رسید
    overhead_account_id        UUID REFERENCES ledger_accounts(id),
    labor_account_id           UUID REFERENCES ledger_accounts(id),
    auto_apply_defaults        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
