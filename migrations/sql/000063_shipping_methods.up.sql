-- 000063_shipping_methods
-- روش‌های ارسال و محاسبه‌ی هزینه‌ی ارسال برای فروشگاه آنلاین.
--
-- هر فروشگاه می‌تواند چند روش ارسال تعریف کند:
--   flat       → هزینه‌ی ثابت
--   free       → ارسال رایگان
--   threshold  → رایگان بالای مبلغ مشخص، وگرنه هزینه‌ی پایه
-- و با free_above می‌توان آستانه‌ی ارسال رایگان تعیین کرد (برای flat هم).

CREATE TABLE IF NOT EXISTS shipping_methods (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name        VARCHAR(120) NOT NULL,           -- مثلاً "پست پیشتاز"، "تیپاکس"، "پیک موتوری"
    description TEXT NOT NULL DEFAULT '',
    cost_type   VARCHAR(20)  NOT NULL DEFAULT 'flat', -- flat | free | threshold
    base_cost   NUMERIC(18,0) NOT NULL DEFAULT 0,     -- هزینه‌ی پایه (ریال)
    free_above  NUMERIC(18,0),                        -- اگر جمع سبد ≥ این مقدار، ارسال رایگان (اختیاری)
    estimated_days VARCHAR(60) NOT NULL DEFAULT '',    -- مثلاً "۲ تا ۳ روز کاری"
    is_active   BOOLEAN NOT NULL DEFAULT true,
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shipping_methods_tenant
    ON shipping_methods (tenant_id, is_active, sort_order);

-- لینک سفارش به روش ارسال انتخاب‌شده
ALTER TABLE customer_orders
    ADD COLUMN IF NOT EXISTS shipping_method_id   UUID REFERENCES shipping_methods(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS shipping_method_name TEXT NOT NULL DEFAULT '';
