-- ════════════════════════════════════════════════════════════════════
-- Migration 000050: Online Storefront (Phase D.1)
-- ════════════════════════════════════════════════════════════════════
-- این migration:
--   ۱. tenants.subdomain — slug یکتا برای subdomain routing (مثلاً armita.rekar.shop)
--   ۲. storefront_settings — تنظیمات per-storefront (نمایش، تماس، policies)
--   ۳. product_storefront — تنظیمات هر محصول برای نمایش آنلاین
--   ۴. customer_orders — سفارش‌های آنلاین (جدا از POS sales)
--   ۵. customer_order_lines — اقلام سفارش
-- ════════════════════════════════════════════════════════════════════

-- ── ۱. tenants.subdomain ───────────────────────────────────────────
-- slug که در URL نشان داده می‌شود. lowercase، فقط حروف و عدد و dash.
ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS subdomain VARCHAR(63) UNIQUE;

CREATE INDEX IF NOT EXISTS idx_tenants_subdomain
    ON tenants(subdomain)
    WHERE subdomain IS NOT NULL;

-- پاکیزگی: subdomain حروف کوچک، عدد، dash؛ شروع/پایان با dash نباشد
DO $$ BEGIN
  ALTER TABLE tenants
    ADD CONSTRAINT chk_tenants_subdomain_format
    CHECK (
      subdomain IS NULL
      OR (
        subdomain ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND LENGTH(subdomain) BETWEEN 2 AND 63
      )
    );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

COMMENT ON COLUMN tenants.subdomain IS
  'slug برای URL — حروف کوچک، عدد، dash. مثلاً armita → armita.rekar.shop';


-- ── ۲. storefront_settings ─────────────────────────────────────────
CREATE TABLE IF NOT EXISTS storefront_settings (
    tenant_id           UUID         PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,

    -- وضعیت کلی
    is_enabled          BOOLEAN      NOT NULL DEFAULT FALSE,

    -- اطلاعات نمایشی
    display_name        VARCHAR(200),  -- اگر nil، از tenants.name
    tagline             VARCHAR(300),
    description         TEXT,

    -- ظاهر
    logo_url            TEXT,
    cover_url           TEXT,
    theme_color         VARCHAR(20) DEFAULT '#15803d', -- پیش‌فرض = Emerald 700

    -- ارتباط
    contact_phone       VARCHAR(50),
    contact_email       VARCHAR(200),
    address             TEXT,
    instagram_handle    VARCHAR(100),
    telegram_handle     VARCHAR(100),

    -- سیاست‌ها
    currency_label      VARCHAR(20)  NOT NULL DEFAULT 'تومان',
    min_order_amount    NUMERIC(20,2) NOT NULL DEFAULT 0,
    allow_guest_checkout BOOLEAN     NOT NULL DEFAULT TRUE,

    -- زمان تحویل
    delivery_note       TEXT,
    -- مثلاً: "تحویل ۱ تا ۳ روز کاری در تهران"

    -- پرداخت
    cash_on_delivery    BOOLEAN      NOT NULL DEFAULT TRUE,
    online_payment      BOOLEAN      NOT NULL DEFAULT FALSE,
    -- (online_payment در فاز E با اتصال به gateway فعال می‌شود)

    -- SEO
    meta_title          VARCHAR(200),
    meta_description    VARCHAR(500),

    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_by          UUID         REFERENCES users(id) ON DELETE SET NULL
);

COMMENT ON TABLE storefront_settings IS
  'تنظیمات فروشگاه آنلاین — هر tenant یک ردیف';


-- ── ۳. product_storefront — per-product online settings ───────────
CREATE TABLE IF NOT EXISTS product_storefront (
    product_id          UUID         PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- آیا در فروشگاه آنلاین نمایش داده می‌شود
    is_listed           BOOLEAN      NOT NULL DEFAULT FALSE,

    -- قیمت آنلاین (می‌تواند با sale_price فروشگاهی متفاوت باشد)
    -- اگر nil، از stock_items.avg_cost × markup یا default tenant استفاده شود
    online_price        NUMERIC(20,2),

    -- توضیحات بازاریابی
    online_title        VARCHAR(300), -- اگر nil، از products.name
    online_description  TEXT,
    online_short_desc   VARCHAR(500),

    -- تصاویر اضافی (URL ها، JSON آرایه)
    gallery_urls        JSONB,

    -- featured (نمایش در صفحه‌ی اصلی)
    is_featured         BOOLEAN      NOT NULL DEFAULT FALSE,
    sort_order          INT          NOT NULL DEFAULT 0,

    -- موجودی نمایشی — اگر nil، از stock_items.SUM(quantity) محاسبه شود
    -- این فیلد فقط برای override موارد خاص است (مثل پیش‌فروش)
    display_stock       NUMERIC(20,2),

    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_product_storefront_listed
    ON product_storefront(tenant_id, is_featured DESC, sort_order ASC)
    WHERE is_listed = TRUE;

COMMENT ON TABLE product_storefront IS
  'تنظیمات هر محصول برای نمایش در فروشگاه آنلاین';


-- ── ۴. customer_orders — سفارش‌های آنلاین ──────────────────────────
-- متفاوت از sales_documents — این سفارش‌های آنلاین هستند که هنوز
-- به فاکتور تبدیل نشده‌اند. وقتی پرداخت شدند و آماده‌ی fulfillment،
-- یک sales_document مرتبط ساخته می‌شود.

DO $$ BEGIN
  CREATE TYPE customer_order_status AS ENUM (
    'pending_payment',    -- در انتظار پرداخت
    'paid',               -- پرداخت‌شده — آماده‌ی آماده‌سازی
    'preparing',          -- در حال آماده‌سازی
    'shipped',            -- ارسال شده
    'delivered',          -- تحویل داده شده
    'cancelled',          -- لغو شده
    'refunded'            -- مرجوع شده
  );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
  CREATE TYPE customer_order_payment_method AS ENUM (
    'cod',                -- پرداخت در محل
    'online_gateway',     -- درگاه آنلاین (فاز E)
    'card_to_card',       -- کارت به کارت (manual verification)
    'manual'              -- ثبت دستی
  );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS customer_orders (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- شماره سفارش — یکتا per tenant، فرمت: ORD-YYYYMMDD-NNNN
    order_number        VARCHAR(30)  NOT NULL,

    -- وضعیت
    status              customer_order_status NOT NULL DEFAULT 'pending_payment',

    -- ── مشتری (می‌تواند guest باشد) ────────────────────────────────
    -- اگر customer_id null باشد، snapshot فیلدهای زیر استفاده می‌شود
    customer_id         UUID         REFERENCES customers(id) ON DELETE SET NULL,
    customer_name       VARCHAR(200) NOT NULL,
    customer_phone      VARCHAR(50)  NOT NULL,
    customer_email      VARCHAR(200),

    -- آدرس تحویل
    shipping_address    TEXT         NOT NULL,
    shipping_city       VARCHAR(100),
    shipping_province   VARCHAR(100),
    shipping_postal_code VARCHAR(20),

    -- یادداشت مشتری
    customer_note       TEXT,

    -- ── مالی ──────────────────────────────────────────────────────
    subtotal            NUMERIC(20,2) NOT NULL DEFAULT 0,
    discount_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    shipping_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount        NUMERIC(20,2) NOT NULL DEFAULT 0,

    -- پرداخت
    payment_method      customer_order_payment_method,
    payment_reference   VARCHAR(200),   -- شماره تراکنش/رهگیری
    paid_at             TIMESTAMPTZ,

    -- لینک به sales_document وقتی تبدیل شد به فاکتور رسمی
    sales_document_id   UUID         REFERENCES sales_documents(id) ON DELETE SET NULL,

    -- timeline
    placed_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    confirmed_at        TIMESTAMPTZ,
    shipped_at          TIMESTAMPTZ,
    delivered_at        TIMESTAMPTZ,
    cancelled_at        TIMESTAMPTZ,
    cancelled_reason    TEXT,

    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_customer_order_number UNIQUE (tenant_id, order_number)
);

CREATE INDEX IF NOT EXISTS idx_customer_orders_tenant_status
    ON customer_orders(tenant_id, status, placed_at DESC);

CREATE INDEX IF NOT EXISTS idx_customer_orders_phone
    ON customer_orders(tenant_id, customer_phone);

COMMENT ON TABLE customer_orders IS
  'سفارش‌های آنلاین — جدا از sales_documents فروشگاهی';


-- ── ۵. customer_order_lines ────────────────────────────────────────
CREATE TABLE IF NOT EXISTS customer_order_lines (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            UUID         NOT NULL REFERENCES customer_orders(id) ON DELETE CASCADE,
    line_no             INT          NOT NULL,

    -- محصول
    product_id          UUID         NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    -- snapshot نام + قیمت در زمان سفارش
    product_name        VARCHAR(300) NOT NULL,
    product_code        VARCHAR(100),
    unit_label          VARCHAR(50),

    -- مقدار
    quantity            NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    unit_price          NUMERIC(20,2) NOT NULL CHECK (unit_price >= 0),
    discount_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_rate            NUMERIC(5,2)  NOT NULL DEFAULT 0,
    line_total          NUMERIC(20,2) NOT NULL,

    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    UNIQUE (order_id, line_no)
);

CREATE INDEX IF NOT EXISTS idx_customer_order_lines_order
    ON customer_order_lines(order_id, line_no);


-- ── ۶. permissions ─────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('store:storefront:read',   'STOREFRONT', 'storefront', 'read',   'مشاهده تنظیمات فروشگاه آنلاین'),
  ('store:storefront:manage', 'STOREFRONT', 'storefront', 'manage', 'مدیریت تنظیمات فروشگاه آنلاین'),
  ('store:order:read',        'STOREFRONT', 'order',      'read',   'مشاهده سفارش‌های آنلاین'),
  ('store:order:manage',      'STOREFRONT', 'order',      'manage', 'مدیریت سفارش‌های آنلاین (تأیید، ارسال)')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'store:storefront:read', 'store:storefront:manage',
    'store:order:read', 'store:order:manage'
  )
ON CONFLICT DO NOTHING;
