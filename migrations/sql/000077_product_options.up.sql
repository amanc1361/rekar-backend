-- 000070_product_options
-- «محصول پارامتری»: گزینه‌های قابل‌تعریف روی کالا که قیمت و مشخصات را تعیین می‌کنند.
-- یک مفهوم برای چهار بازار:
--   چاپ بنر     → عرض × ارتفاع (عددی) + مساحت (محاسبه‌ای) + لمینت/نصب (افزودنی)
--   پوشاک       → رنگ + سایز (انتخابی) — با واریانت موجودی جدا (migration بعدی)
--   خدمات       → ساعت/تعداد (عددی) × نرخ
--   تولیدی      → مشخصات سفارش (ترکیب همه)
--
-- روش قیمت‌گذاری با «الگوی آماده» است نه فرمول آزاد — کاربرپسند و بدون گیجی:
--   pricing_mode روی محصول:
--     'fixed'      = قیمت ثابت (رفتار قبلی)
--     'per_unit'   = قیمت پایه × مقدار یک گزینه‌ی عددی (مثلاً ساعت، تعداد)
--     'per_area'   = قیمت پایه × (گزینه‌ی عرض × گزینه‌ی ارتفاع)  ← بنر
--     'per_length' = قیمت پایه × گزینه‌ی طول
--   + افزودنی‌ها: هر کدام یا مبلغ ثابت، یا per واحد همان مبنا (مثلاً لمینت per مترمربع)

-- روش قیمت‌گذاری و قیمت پایه روی محصول
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS pricing_mode   TEXT NOT NULL DEFAULT 'fixed',
    ADD COLUMN IF NOT EXISTS base_price     NUMERIC(20,4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS pricing_unit_label TEXT NOT NULL DEFAULT '';  -- «مترمربع»، «ساعت»، «متر» — فقط برای نمایش

-- گزینه‌های محصول
CREATE TABLE IF NOT EXISTS product_options (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id    UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    key           TEXT NOT NULL,              -- شناسه‌ی پایدار: width, height, color, laminate…
    label         TEXT NOT NULL,              -- برچسب نمایشی: «عرض (متر)»
    kind          TEXT NOT NULL,              -- select | number | addon
    role          TEXT NOT NULL DEFAULT '',   -- نقش در قیمت‌گذاری: width | height | length | quantity | '' (بدون نقش)
    is_required   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order    INT NOT NULL DEFAULT 0,
    -- number
    min_value     NUMERIC(20,4),
    max_value     NUMERIC(20,4),
    step_value    NUMERIC(20,4),
    default_value NUMERIC(20,4),
    unit_label    TEXT NOT NULL DEFAULT '',   -- «متر»، «ساعت»
    -- addon
    addon_price      NUMERIC(20,4) NOT NULL DEFAULT 0,
    addon_price_mode TEXT NOT NULL DEFAULT 'fixed', -- fixed | per_base (per مترمربع/ساعت — همان مبنای محصول)
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT product_options_kind_chk CHECK (kind IN ('select','number','addon')),
    CONSTRAINT product_options_unique_key UNIQUE (product_id, key)
);
CREATE INDEX IF NOT EXISTS idx_product_options_product ON product_options(tenant_id, product_id);

-- مقادیر گزینه‌های انتخابی (رنگ: قرمز/آبی…، جنس بنر: فلکسی/مش…)
CREATE TABLE IF NOT EXISTS product_option_values (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    option_id   UUID NOT NULL REFERENCES product_options(id) ON DELETE CASCADE,
    value       TEXT NOT NULL,                -- «قرمز»
    price_delta NUMERIC(20,4) NOT NULL DEFAULT 0, -- اضافه‌بها (fixed) یا per_base طبق delta_mode
    delta_mode  TEXT NOT NULL DEFAULT 'fixed',    -- fixed | per_base
    sort_order  INT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    CONSTRAINT product_option_values_unique UNIQUE (option_id, value)
);

-- snapshot گزینه‌های انتخاب‌شده روی خط فاکتور (برای چاپ: «بنر ۲×۳ = ۶ مترمربع، لمینت، نصب»)
-- quantity و unit_price همچنان عددند → حسابداری/انبار هیچ تغییری نمی‌بینند.
ALTER TABLE sales_document_lines
    ADD COLUMN IF NOT EXISTS options_snapshot JSONB,
    ADD COLUMN IF NOT EXISTS options_summary  TEXT NOT NULL DEFAULT ''; -- متن آماده‌ی چاپ
