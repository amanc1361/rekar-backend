-- 000108_product_variant_foundation
--
-- بازطراحی پایه‌ی کالا (تصمیم مالک محصول: معماری صحیح نهایی، بدون سازگاری
-- با ماژول‌های قدیمی جز حسابداری؛ داده‌ی آزمایشی کالا و انبار پاک می‌شود):
--
--   Product          هویت کالا (کد، نام، نوع، دسته، واحد اصلی، ساختار، ردیابی،
--                    نقطه سفارش، پروفایل مالیات)
--   ProductVariant   واحد واقعی قابل خرید، فروش و نگهداری. کالای ساده یک گونه‌ی
--                    پیش‌فرض دارد؛ کالای متغیر چند گونه بر اساس ویژگی‌ها
--   Unit / ProductUnit        فهرست واحد شرکت؛ واحد اصلی و فرعی با ضریب تبدیل
--   ProductAttribute(Value)   ویژگی‌های سطح شرکت (رنگ، سایز، …) — نه JSON
--   ProductBarcode            بارکد گونه، اختیاراً برای یک واحد؛ یکتا در شرکت
--   TaxProfile                نرخ مالیات قابل استفاده‌ی مجدد
--   PriceList / ProductVariantPrice   قیمت فروش (جدا از بهای تمام‌شده‌ی انبار)
--   InventoryBatch / InventorySerial  زیرساخت ردیابی بچ و سریال
--
-- انبار (موجودی، حرکت، ردیف سند، انبارگردانی، موقعیت) از این پس به گونه
-- (variant_id) ارجاع دارد. ماژول‌های دیگر (فروش، خرید، تولید، …) بعداً بر
-- اساس گونه بازنویسی می‌شوند؛ فعلاً فقط قید FK آن‌ها به کالا برداشته می‌شود.
-- حسابداری دست نمی‌خورد: حساب‌ها را قالب‌های موتور ثبت تعیین می‌کنند، نه کالا.

-- ── ۱. قید FK ماژول‌های دیگر به کالا (بازنویسی آینده بر اساس گونه) ──────
ALTER TABLE bills_of_materials      DROP CONSTRAINT IF EXISTS bills_of_materials_product_id_fkey;
ALTER TABLE bom_items               DROP CONSTRAINT IF EXISTS bom_items_component_product_id_fkey;
ALTER TABLE customer_order_lines    DROP CONSTRAINT IF EXISTS customer_order_lines_product_id_fkey;
ALTER TABLE material_issue_items    DROP CONSTRAINT IF EXISTS material_issue_items_product_id_fkey;
ALTER TABLE production_orders       DROP CONSTRAINT IF EXISTS production_orders_product_id_fkey;
ALTER TABLE purchase_document_lines DROP CONSTRAINT IF EXISTS purchase_document_lines_product_id_fkey;
ALTER TABLE sales_document_lines    DROP CONSTRAINT IF EXISTS sales_document_lines_product_id_fkey;

-- ── ۲. پاک‌سازی داده‌ی آزمایشی کالا و انبار ──────────────────────────
DELETE FROM stock_movements;
DELETE FROM inventory_document_lines;
DELETE FROM inventory_documents;
DELETE FROM inv_document_sequences;
DELETE FROM stock_count_lines;
DELETE FROM stock_counts;
DELETE FROM stock_items;
DELETE FROM product_locations;
DROP TABLE IF EXISTS inventory_serials CASCADE;
DROP TABLE IF EXISTS inventory_batches CASCADE;
DROP TABLE IF EXISTS price_list_items CASCADE;
DROP TABLE IF EXISTS price_lists CASCADE;
DROP TABLE IF EXISTS product_units CASCADE;
DELETE FROM product_images;
DELETE FROM products;

-- ── ۳. فهرست واحد شرکت ─────────────────────────────────────────────
CREATE TYPE unit_group AS ENUM ('count', 'weight', 'volume', 'length', 'area', 'other');
CREATE TABLE units (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name       VARCHAR(50) NOT NULL CHECK (btrim(name) <> ''),
    unit_group unit_group NOT NULL DEFAULT 'other',
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

-- ── ۴. پروفایل مالیات ──────────────────────────────────────────────
CREATE TABLE tax_profiles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    title      VARCHAR(100) NOT NULL CHECK (btrim(title) <> ''),
    rate       NUMERIC(5,2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, title)
);
CREATE UNIQUE INDEX uq_tax_profiles_default ON tax_profiles (tenant_id) WHERE is_default;

-- ── ۵. کالا: فقط هویت ──────────────────────────────────────────────
CREATE TYPE product_structure_type AS ENUM ('simple', 'variable');
ALTER TABLE products
    DROP COLUMN IF EXISTS base_unit,
    DROP COLUMN IF EXISTS track_stock,
    DROP COLUMN IF EXISTS max_stock_level,
    DROP COLUMN IF EXISTS barcode,
    DROP COLUMN IF EXISTS image_url,
    DROP COLUMN IF EXISTS tax_rate,
    DROP COLUMN IF EXISTS inventory_account_id,
    DROP COLUMN IF EXISTS cogs_account_id,
    DROP COLUMN IF EXISTS revenue_account_id,
    DROP COLUMN IF EXISTS pricing_mode,
    DROP COLUMN IF EXISTS base_price,
    DROP COLUMN IF EXISTS pricing_unit_label,
    DROP COLUMN IF EXISTS parent_product_id,
    DROP COLUMN IF EXISTS has_variants,
    DROP COLUMN IF EXISTS variant_attrs,
    DROP COLUMN IF EXISTS variant_label,
    DROP COLUMN IF EXISTS production_mode,
    DROP COLUMN IF EXISTS mto_quantity_source;
ALTER TABLE products RENAME COLUMN tracking_mode TO tracking_type;
ALTER TABLE products
    ALTER COLUMN reorder_point SET DEFAULT 0,
    ALTER COLUMN reorder_point SET NOT NULL,
    ADD CONSTRAINT products_reorder_point_nonneg CHECK (reorder_point >= 0),
    ADD COLUMN base_unit_id   UUID NOT NULL REFERENCES units(id),
    ADD COLUMN structure_type product_structure_type NOT NULL DEFAULT 'simple',
    ADD COLUMN tax_profile_id UUID REFERENCES tax_profiles(id),
    ADD CONSTRAINT products_code_not_blank CHECK (btrim(code) <> ''),
    ADD CONSTRAINT products_name_not_blank CHECK (btrim(name) <> '');
-- UNIQUE (tenant_id, code) از قبل وجود دارد
CREATE INDEX IF NOT EXISTS idx_products_tenant_name ON products (tenant_id, name);
CREATE INDEX IF NOT EXISTS idx_products_category ON products (category_id);

-- ── ۵ب. قیمت‌گذاری پارامتری (قابلیت مستقل) ────────────────────────
-- محصولی که قیمتش از ابعاد یا مقدار سفارش حساب می‌شود (بنر: عرض×ارتفاع،
-- پارچه: طول، خدمت: ساعت) همراه گزینه‌های افزوده (product_options). از قیمت
-- گونه جداست: قیمت پایه از فهرست قیمت (سرویس حل قیمت) می‌آید و این جدول فقط
-- الگوی محاسبه را نگه می‌دارد. نبودِ ردیف = کالای عادی با قیمت ثابت.
CREATE TABLE product_parametric_pricing (
    product_id   UUID PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    pricing_mode VARCHAR(20) NOT NULL CHECK (pricing_mode IN ('per_unit', 'per_area', 'per_length')),
    unit_label   VARCHAR(30) NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── ۶. واحدهای کالا: اصلی (ضریب ۱) و فرعی ──────────────────────────
CREATE TABLE product_units (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id        UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    unit_id           UUID NOT NULL REFERENCES units(id),
    conversion_factor NUMERIC(20,6) NOT NULL CHECK (conversion_factor > 0),
    is_base           BOOLEAN NOT NULL DEFAULT FALSE,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (product_id, unit_id),
    CHECK (NOT is_base OR conversion_factor = 1)
);
CREATE UNIQUE INDEX uq_product_units_base ON product_units (product_id) WHERE is_base;

-- ── ۷. ویژگی‌ها ─────────────────────────────────────────────────────
CREATE TABLE product_attributes (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code       VARCHAR(50) NOT NULL CHECK (btrim(code) <> ''),
    name       VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE TABLE product_attribute_values (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    attribute_id UUID NOT NULL REFERENCES product_attributes(id) ON DELETE CASCADE,
    code         VARCHAR(50) NOT NULL CHECK (btrim(code) <> ''),
    value        VARCHAR(100) NOT NULL CHECK (btrim(value) <> ''),
    sort_order   INT NOT NULL DEFAULT 0,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (attribute_id, code),
    UNIQUE (id, attribute_id) -- برای FK ترکیبی: مقدار باید مال همان ویژگی باشد
);
CREATE TABLE product_attribute_assignments (
    product_id   UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    attribute_id UUID NOT NULL REFERENCES product_attributes(id),
    sequence     INT NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, attribute_id)
);

-- ── ۸. گونه ─────────────────────────────────────────────────────────
CREATE TABLE product_variants (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id      UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sku             VARCHAR(100),
    -- ترکیب مقادیر ویژگی به‌صورت شناسه‌های مرتب‌شده؛ برای گونه‌ی پیش‌فرض کالای ساده ''
    combination_key TEXT NOT NULL DEFAULT '',
    is_default      BOOLEAN NOT NULL DEFAULT FALSE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order      INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (product_id, combination_key),        -- ترکیب تکراری ممنوع
    UNIQUE (id, product_id),                     -- برای FK ترکیبی
    CHECK (sku IS NULL OR btrim(sku) <> '')
);
CREATE UNIQUE INDEX uq_product_variants_sku ON product_variants (tenant_id, sku) WHERE sku IS NOT NULL;
CREATE UNIQUE INDEX uq_product_variants_default ON product_variants (product_id) WHERE is_default;
CREATE INDEX idx_product_variants_product ON product_variants (product_id);

CREATE TABLE product_variant_attribute_values (
    variant_id   UUID NOT NULL,
    product_id   UUID NOT NULL,
    attribute_id UUID NOT NULL,
    value_id     UUID NOT NULL,
    PRIMARY KEY (variant_id, attribute_id),      -- یک مقدار برای هر ویژگی
    FOREIGN KEY (variant_id, product_id) REFERENCES product_variants (id, product_id) ON DELETE CASCADE,
    -- ویژگی باید به همین کالا تخصیص یافته باشد
    FOREIGN KEY (product_id, attribute_id) REFERENCES product_attribute_assignments (product_id, attribute_id),
    -- مقدار باید مال همان ویژگی باشد
    FOREIGN KEY (value_id, attribute_id) REFERENCES product_attribute_values (id, attribute_id)
);
CREATE INDEX idx_pvav_value ON product_variant_attribute_values (value_id);

-- ── ۹. بارکد ────────────────────────────────────────────────────────
CREATE TABLE product_barcodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    variant_id      UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    product_unit_id UUID REFERENCES product_units(id) ON DELETE CASCADE,
    barcode         VARCHAR(64) NOT NULL CHECK (btrim(barcode) <> ''),
    is_primary      BOOLEAN NOT NULL DEFAULT FALSE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, barcode)
);
CREATE INDEX idx_product_barcodes_variant ON product_barcodes (variant_id);

-- ── ۱۰. تصویر: سطح کالا یا گونه ─────────────────────────────────────
ALTER TABLE product_images ADD COLUMN variant_id UUID REFERENCES product_variants(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_product_images_product ON product_images (product_id, sort_order);

-- ── ۱۱. قیمت فروش ───────────────────────────────────────────────────
-- فهرست مشتق: قیمتی که در خود فهرست نیست = قیمت فهرست پایه × ضریب + افزوده
-- (جایگزین روش «فرمول» قبلی که قیمت را از قیمت پایه‌ی کالا مشتق می‌کرد)
CREATE TABLE price_lists (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code               VARCHAR(30) NOT NULL CHECK (btrim(code) <> ''),
    title              VARCHAR(100) NOT NULL CHECK (btrim(title) <> ''),
    currency_code      VARCHAR(3) NOT NULL DEFAULT 'IRR',
    base_price_list_id UUID REFERENCES price_lists(id),
    price_multiplier   NUMERIC(12,6),
    price_offset       NUMERIC(20,4),
    is_default         BOOLEAN NOT NULL DEFAULT FALSE,
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code),
    CHECK (base_price_list_id IS NULL OR base_price_list_id <> id),
    CHECK (price_multiplier IS NULL OR price_multiplier > 0)
);
CREATE UNIQUE INDEX uq_price_lists_default ON price_lists (tenant_id) WHERE is_default;

CREATE TABLE product_variant_prices (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    price_list_id   UUID NOT NULL REFERENCES price_lists(id) ON DELETE CASCADE,
    variant_id      UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    product_unit_id UUID REFERENCES product_units(id) ON DELETE CASCADE, -- NULL = واحد اصلی
    price           NUMERIC(20,4) NOT NULL CHECK (price >= 0),
    start_date      DATE,
    end_date        DATE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_date IS NULL OR start_date IS NULL OR end_date >= start_date)
);
-- جست‌وجوی قیمت: فهرست + گونه + واحد، تازه‌ترین شروع اول
CREATE INDEX idx_pvp_lookup ON product_variant_prices (price_list_id, variant_id, product_unit_id, start_date DESC NULLS LAST) WHERE is_active;
-- یک قیمت برای هر (فهرست، گونه، واحد، تاریخ شروع)
CREATE UNIQUE INDEX uq_pvp_slot ON product_variant_prices
    (price_list_id, variant_id, COALESCE(product_unit_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(start_date, '-infinity'::date));
ALTER TABLE sales_documents ADD CONSTRAINT sales_documents_price_list_id_fkey
    FOREIGN KEY (price_list_id) REFERENCES price_lists(id) ON DELETE SET NULL NOT VALID;

-- ── ۱۲. ردیابی: بچ و سریال (زیرساخت) ───────────────────────────────
CREATE TABLE inventory_batches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    variant_id      UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    batch_number    VARCHAR(100) NOT NULL CHECK (btrim(batch_number) <> ''),
    production_date DATE,
    expiration_date DATE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (variant_id, batch_number),
    CHECK (expiration_date IS NULL OR production_date IS NULL OR expiration_date >= production_date)
);
DROP TYPE IF EXISTS serial_status;
CREATE TYPE serial_status AS ENUM ('available', 'reserved', 'issued', 'returned', 'scrapped');
CREATE TABLE inventory_serials (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    variant_id    UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    serial_number VARCHAR(100) NOT NULL CHECK (btrim(serial_number) <> ''),
    status        serial_status NOT NULL DEFAULT 'available',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, serial_number)
);
CREATE INDEX idx_inventory_serials_variant ON inventory_serials (variant_id, status);
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_batch_id_fkey
    FOREIGN KEY (batch_id) REFERENCES inventory_batches(id);

-- ── ۱۳. انبار: ارجاع به گونه ────────────────────────────────────────
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT c.conname, c.conrelid::regclass AS tbl FROM pg_constraint c
              WHERE c.contype = 'f' AND c.confrelid = 'products'::regclass
                AND c.conrelid::regclass::text IN ('stock_items','stock_movements','inventory_document_lines','stock_count_lines','product_locations')
    LOOP
        EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', r.tbl, r.conname);
    END LOOP;
END $$;
ALTER TABLE stock_items              RENAME COLUMN product_id TO variant_id;
ALTER TABLE stock_movements          RENAME COLUMN product_id TO variant_id;
ALTER TABLE inventory_document_lines RENAME COLUMN product_id TO variant_id;
ALTER TABLE stock_count_lines        RENAME COLUMN product_id TO variant_id;
ALTER TABLE product_locations        RENAME COLUMN product_id TO variant_id;
ALTER TABLE stock_items              ADD FOREIGN KEY (variant_id) REFERENCES product_variants(id);
ALTER TABLE stock_movements          ADD FOREIGN KEY (variant_id) REFERENCES product_variants(id);
ALTER TABLE inventory_document_lines ADD FOREIGN KEY (variant_id) REFERENCES product_variants(id);
ALTER TABLE stock_count_lines        ADD FOREIGN KEY (variant_id) REFERENCES product_variants(id);
ALTER TABLE product_locations        ADD FOREIGN KEY (variant_id) REFERENCES product_variants(id) ON DELETE CASCADE;

-- ── ۱۴. پیش‌فرض‌های هر شرکت: واحدها، مالیات ارزش افزوده، فهرست قیمت فروش ──
CREATE OR REPLACE FUNCTION seed_product_defaults(p_tenant uuid) RETURNS void AS $$
BEGIN
    INSERT INTO units (tenant_id, name, unit_group)
    SELECT p_tenant, u.name, u.grp::unit_group FROM (VALUES
        ('عدد','count'),('دستگاه','count'),('جفت','count'),('دست','count'),('بسته','count'),('کارتن','count'),
        ('جعبه','count'),('پالت','count'),('رول','count'),('شاخه','count'),('برگ','count'),('تخته','count'),
        ('کیلوگرم','weight'),('گرم','weight'),('تن','weight'),('مثقال','weight'),
        ('لیتر','volume'),('میلی‌لیتر','volume'),('مترمکعب','volume'),('سی‌سی','volume'),('بشکه','volume'),
        ('متر','length'),('سانتی‌متر','length'),('میلی‌متر','length'),('کیلومتر','length'),
        ('مترمربع','area'),('سانتی‌مترمربع','area')
    ) AS u(name, grp)
    ON CONFLICT (tenant_id, name) DO NOTHING;
    INSERT INTO tax_profiles (tenant_id, title, rate, is_default)
    SELECT p_tenant, 'مالیات بر ارزش افزوده', 10, TRUE
     WHERE NOT EXISTS (SELECT 1 FROM tax_profiles WHERE tenant_id = p_tenant);
    INSERT INTO price_lists (tenant_id, code, title, is_default)
    SELECT p_tenant, 'RETAIL', 'فروش', TRUE
     WHERE NOT EXISTS (SELECT 1 FROM price_lists WHERE tenant_id = p_tenant);
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION trg_seed_product_defaults() RETURNS trigger AS $$
BEGIN
    PERFORM seed_product_defaults(NEW.id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_seed_product_defaults AFTER INSERT ON tenants
    FOR EACH ROW EXECUTE FUNCTION trg_seed_product_defaults();

SELECT seed_product_defaults(id) FROM tenants;

-- ── ۱۵. نمای گونه برای انبار و گزارش‌ها ─────────────────────────────
-- همه‌ی کوئری‌های انبار نام، کد و برچسب گونه را از همین‌جا می‌خوانند (به‌جای
-- تکرار join چندجدولی). برچسب: مقادیر ویژگی به ترتیب تخصیص («مشکی / M»)؛
-- برای گونه‌ی پیش‌فرض کالای ساده خالی.
CREATE VIEW variant_catalog AS
SELECT v.id AS variant_id, v.tenant_id, v.product_id, v.sku, v.is_default,
       v.is_active AND p.is_active AS is_active,
       p.code, p.name, COALESCE(l.label, '') AS label,
       CASE WHEN COALESCE(l.label, '') = '' THEN p.name ELSE p.name || ' (' || l.label || ')' END AS display_name,
       u.name AS base_unit, p.base_unit_id, p.product_type, p.tracking_type, p.reorder_point, p.category_id
  FROM product_variants v
  JOIN products p ON p.id = v.product_id
  JOIN units u ON u.id = p.base_unit_id
  LEFT JOIN LATERAL (
      SELECT string_agg(av.value, ' / ' ORDER BY a.sequence) AS label
        FROM product_variant_attribute_values x
        JOIN product_attribute_values av ON av.id = x.value_id
        JOIN product_attribute_assignments a ON a.product_id = x.product_id AND a.attribute_id = x.attribute_id
       WHERE x.variant_id = v.id
  ) l ON TRUE;
