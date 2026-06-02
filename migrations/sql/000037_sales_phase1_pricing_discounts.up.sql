-- ════════════════════════════════════════════════════════════════════
-- Migration 000037: Sales Phase 1 — Price Lists & Discounts
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) Price Lists
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS price_lists (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    name               VARCHAR(100) NOT NULL,
    code               VARCHAR(50),
    description        TEXT,

    -- نوع پیش‌فرض: absolute یا formula
    -- absolute: قیمت مستقیم (مثلاً ۱۰۰۰۰۰)
    -- formula:  فرمول روی قیمت پایه (مثلاً 0.9 = ۱۰٪ تخفیف)
    default_pricing_method TEXT NOT NULL DEFAULT 'absolute'
        CHECK (default_pricing_method IN ('absolute', 'formula')),

    currency_code      VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- آیا فاکتور حتی برای محصولاتی که در این لیست نیستند، از قیمت محصول استفاده کند؟
    fallback_to_product_price BOOLEAN NOT NULL DEFAULT TRUE,

    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    is_default         BOOLEAN NOT NULL DEFAULT FALSE,  -- اگر مشتری price_list ندارد، این استفاده می‌شود

    -- زمان‌بندی اختیاری
    valid_from         DATE,
    valid_to           DATE,

    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, name),
    UNIQUE(tenant_id, code) DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX IF NOT EXISTS idx_price_lists_tenant
  ON price_lists(tenant_id, is_active);

-- اطمینان از حداکثر یک default per tenant
CREATE UNIQUE INDEX IF NOT EXISTS idx_price_lists_default
  ON price_lists(tenant_id) WHERE is_default = TRUE;

COMMENT ON TABLE price_lists IS
  'لیست‌های قیمت — هر مشتری به یکی متصل می‌شود برای قیمت‌های متفاوت';

-- ──────────────────────────────────────────────────────────────────
-- ۲) Price List Items — قیمت per محصول per لیست
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS price_list_items (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    price_list_id      UUID NOT NULL REFERENCES price_lists(id) ON DELETE CASCADE,
    product_id         UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,

    -- نوع: absolute یا formula
    pricing_method     TEXT NOT NULL
        CHECK (pricing_method IN ('absolute', 'formula')),

    -- absolute: مبلغ مستقیم
    absolute_price     DECIMAL(20, 4),

    -- formula: ضریب روی قیمت پایه + offset
    -- مثلاً multiplier=0.9, offset=0 → 10% off
    --    multiplier=1.0, offset=-1000 → 1000 less
    --    multiplier=1.1, offset=0 → 10% markup
    formula_multiplier DECIMAL(10, 6),
    formula_offset     DECIMAL(20, 4),

    -- محدودیت مقدار (اختیاری) — برای bulk pricing
    min_quantity       DECIMAL(20, 4) DEFAULT 0,

    notes              TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, price_list_id, product_id, min_quantity)
);

CREATE INDEX IF NOT EXISTS idx_pl_items_lookup
  ON price_list_items(price_list_id, product_id, min_quantity DESC);

COMMENT ON TABLE price_list_items IS
  'قیمت per محصول per لیست — می‌تواند absolute یا formula باشد';

-- ──────────────────────────────────────────────────────────────────
-- ۳) اضافه‌کردن price_list_id به customers (floating_subs)
-- ──────────────────────────────────────────────────────────────────
-- ما از floating_subs برای customer استفاده می‌کنیم
-- یک ستون اضافه می‌کنیم به floating_subs برای price_list_id
ALTER TABLE floating_subs
    ADD COLUMN IF NOT EXISTS price_list_id UUID REFERENCES price_lists(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS credit_limit DECIMAL(20, 4);  -- برای فاز بعد (Credit Limit)

CREATE INDEX IF NOT EXISTS idx_floating_subs_price_list
  ON floating_subs(price_list_id) WHERE price_list_id IS NOT NULL;

-- ──────────────────────────────────────────────────────────────────
-- ۴) Discount Coupons
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS discount_coupons (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    code                VARCHAR(50) NOT NULL,  -- "WINTER2024", "VIP10"
    name                VARCHAR(100) NOT NULL,
    description         TEXT,

    -- نوع تخفیف
    discount_type       TEXT NOT NULL
        CHECK (discount_type IN ('percentage', 'fixed')),

    -- مقدار: درصد (0-100) یا مبلغ ثابت
    discount_value      DECIMAL(20, 4) NOT NULL CHECK (discount_value > 0),

    -- محدودیت
    -- حداقل مبلغ فاکتور برای فعال شدن
    min_invoice_amount  DECIMAL(20, 4) DEFAULT 0,
    -- حداکثر تخفیف (در درصدی — مثلاً ۱۰٪ ولی حداکثر ۵۰,۰۰۰)
    max_discount_amount DECIMAL(20, 4),

    -- زمان اعتبار
    valid_from          DATE NOT NULL,
    valid_to            DATE NOT NULL,

    -- محدودیت استفاده
    max_usage_total     INT,  -- NULL = unlimited
    max_usage_per_customer INT DEFAULT 1,  -- چند بار هر مشتری بتواند استفاده کند

    -- آمار استفاده
    current_usage_count INT NOT NULL DEFAULT 0,

    is_active           BOOLEAN NOT NULL DEFAULT TRUE,

    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, code),
    CHECK (valid_to >= valid_from)
);

CREATE INDEX IF NOT EXISTS idx_coupons_lookup
  ON discount_coupons(tenant_id, code, is_active);
CREATE INDEX IF NOT EXISTS idx_coupons_active
  ON discount_coupons(tenant_id, valid_from, valid_to)
  WHERE is_active = TRUE;

COMMENT ON TABLE discount_coupons IS
  'کوپن‌های تخفیف با کد منحصربه‌فرد و محدودیت‌های زمانی/استفاده';

-- ──────────────────────────────────────────────────────────────────
-- ۵) Coupon Usages — ردیابی استفاده per customer
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS coupon_usages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    coupon_id           UUID NOT NULL REFERENCES discount_coupons(id) ON DELETE CASCADE,
    sales_document_id   UUID NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    customer_id         UUID NOT NULL REFERENCES floating_subs(id) ON DELETE CASCADE,

    discount_applied    DECIMAL(20, 4) NOT NULL,

    used_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(sales_document_id)  -- هر فاکتور فقط یک کوپن دارد
);

CREATE INDEX IF NOT EXISTS idx_coupon_usages_customer
  ON coupon_usages(tenant_id, coupon_id, customer_id);

-- ──────────────────────────────────────────────────────────────────
-- ۶) اضافه‌کردن discount fields به sales_documents
-- ──────────────────────────────────────────────────────────────────
ALTER TABLE sales_documents
    -- price list استفاده‌شده (snapshot برای audit)
    ADD COLUMN IF NOT EXISTS price_list_id UUID REFERENCES price_lists(id) ON DELETE SET NULL,

    -- تخفیف کل سند
    -- نوع: percentage یا fixed
    ADD COLUMN IF NOT EXISTS doc_discount_type TEXT
        CHECK (doc_discount_type IN ('percentage', 'fixed', NULL)),
    ADD COLUMN IF NOT EXISTS doc_discount_value DECIMAL(20, 4) DEFAULT 0,
    -- مبلغ نهایی تخفیف کل سند (محاسبه‌شده)
    ADD COLUMN IF NOT EXISTS doc_discount_amount DECIMAL(20, 4) DEFAULT 0,

    -- کوپن استفاده‌شده
    ADD COLUMN IF NOT EXISTS coupon_id UUID REFERENCES discount_coupons(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS coupon_discount_amount DECIMAL(20, 4) DEFAULT 0,

    -- مبالغ خلاصه (محاسبه‌شده در ذخیره)
    -- subtotal: جمع items قبل از تخفیف کل سند
    -- discount_amount_total = doc_discount_amount + coupon_discount_amount + sum(item discounts)
    ADD COLUMN IF NOT EXISTS subtotal DECIMAL(20, 4) DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_discount_amount DECIMAL(20, 4) DEFAULT 0;

-- ──────────────────────────────────────────────────────────────────
-- ۷) اضافه‌کردن discount fields به sales_document_lines
-- ──────────────────────────────────────────────────────────────────
ALTER TABLE sales_document_lines
    -- قیمت پایه (قبل از تخفیف per item) — برای audit
    ADD COLUMN IF NOT EXISTS base_unit_price DECIMAL(20, 4),

    -- تخفیف per item
    ADD COLUMN IF NOT EXISTS item_discount_type TEXT
        CHECK (item_discount_type IN ('percentage', 'fixed', NULL)),
    ADD COLUMN IF NOT EXISTS item_discount_value DECIMAL(20, 4) DEFAULT 0,
    -- مبلغ نهایی تخفیف per item per unit (محاسبه‌شده)
    ADD COLUMN IF NOT EXISTS item_discount_amount DECIMAL(20, 4) DEFAULT 0;

-- ──────────────────────────────────────────────────────────────────
-- ۸) حساب «تخفیف فروش» — از sales_settings.default_discount_account_id
--     که از migration 010 موجود است استفاده می‌شود (نیازی به افزودن نیست)
-- ──────────────────────────────────────────────────────────────────

-- ──────────────────────────────────────────────────────────────────
-- ۹) Helper Function — محاسبه قیمت از price list با قیمت پایه از caller
-- ──────────────────────────────────────────────────────────────────
-- قیمت پایه (p_base_price) از caller پاس می‌شود چون products جدولی برای 
-- قیمت پایه ندارد — قیمت در زمان فاکتور تعیین می‌شود.
CREATE OR REPLACE FUNCTION resolve_price(
    p_price_list_id UUID,
    p_product_id UUID,
    p_base_price DECIMAL,
    p_quantity DECIMAL
) RETURNS DECIMAL AS $$
DECLARE
    v_method TEXT;
    v_absolute DECIMAL;
    v_multiplier DECIMAL;
    v_offset DECIMAL;
    v_fallback BOOLEAN;
BEGIN
    -- اگر price_list_id null باشد، قیمت پایه برمی‌گردد
    IF p_price_list_id IS NULL THEN
        RETURN p_base_price;
    END IF;

    -- یافتن match بهترین: بزرگ‌ترین min_quantity که <= quantity
    SELECT pricing_method, absolute_price, formula_multiplier, formula_offset
    INTO v_method, v_absolute, v_multiplier, v_offset
    FROM price_list_items
    WHERE price_list_id = p_price_list_id
      AND product_id = p_product_id
      AND min_quantity <= p_quantity
    ORDER BY min_quantity DESC
    LIMIT 1;

    IF NOT FOUND THEN
        -- محصول در price list نیست
        SELECT fallback_to_product_price INTO v_fallback
        FROM price_lists WHERE id = p_price_list_id;

        IF v_fallback IS TRUE THEN
            RETURN p_base_price;
        ELSE
            RETURN NULL;  -- مشخص نشده — caller باید decide کند
        END IF;
    END IF;

    IF v_method = 'absolute' THEN
        RETURN COALESCE(v_absolute, p_base_price);
    ELSIF v_method = 'formula' THEN
        RETURN GREATEST(0, p_base_price * COALESCE(v_multiplier, 1) + COALESCE(v_offset, 0));
    END IF;

    RETURN p_base_price;
END;
$$ LANGUAGE plpgsql IMMUTABLE;

COMMENT ON FUNCTION resolve_price IS
  'قیمت محصول را با اعمال price list محاسبه می‌کند';

-- ──────────────────────────────────────────────────────────────────
-- ۱۰) Permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('sales:pricelist:read',    'SALES', 'price_list', 'read',   'مشاهده لیست قیمت'),
  ('sales:pricelist:manage',  'SALES', 'price_list', 'manage', 'مدیریت لیست قیمت'),
  ('sales:coupon:read',       'SALES', 'coupon',     'read',   'مشاهده کوپن'),
  ('sales:coupon:manage',     'SALES', 'coupon',     'manage', 'مدیریت کوپن')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'sales:pricelist:read', 'sales:pricelist:manage',
    'sales:coupon:read', 'sales:coupon:manage'
  )
ON CONFLICT DO NOTHING;
