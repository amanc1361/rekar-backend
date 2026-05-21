-- Inventory module schema
-- 8 tables: product_categories, products, warehouses, stock_items,
--           stock_movements, inventory_documents, document_lines, valuation_layers

-- ── Product Categories (tree) ───────────────────────────────────────

CREATE TABLE IF NOT EXISTS product_categories (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    parent_id       UUID REFERENCES product_categories(id) ON DELETE SET NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    path            TEXT NOT NULL DEFAULT '',
    level           INT  NOT NULL DEFAULT 0,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, parent_id, name)
);
CREATE INDEX idx_product_categories_tenant ON product_categories(tenant_id);
CREATE INDEX idx_product_categories_parent ON product_categories(parent_id);

-- ── Products ────────────────────────────────────────────────────────

CREATE TYPE product_type AS ENUM ('goods', 'service', 'raw_material', 'semi_finished', 'finished_goods');
CREATE TYPE valuation_method AS ENUM ('fifo', 'weighted_average', 'moving_average');

CREATE TABLE IF NOT EXISTS products (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    category_id         UUID REFERENCES product_categories(id) ON DELETE SET NULL,
    code                TEXT NOT NULL,
    name                TEXT NOT NULL,
    description         TEXT,
    product_type        product_type NOT NULL DEFAULT 'goods',
    -- واحدهای اندازه‌گیری
    base_unit           TEXT NOT NULL DEFAULT 'عدد', -- 'کیلوگرم'، 'متر'
    -- قیمت‌گذاری
    valuation_method    valuation_method NOT NULL DEFAULT 'weighted_average',
    -- اطلاعات کنترلی
    track_stock         BOOLEAN NOT NULL DEFAULT TRUE,  -- خدمات track نمی‌شوند
    min_stock_level     NUMERIC(20,4) NOT NULL DEFAULT 0,
    max_stock_level     NUMERIC(20,4),
    reorder_point       NUMERIC(20,4),
    -- اطلاعات اضافی
    barcode             TEXT,
    sku                 TEXT,
    image_url           TEXT,
    tax_rate            NUMERIC(5,2) NOT NULL DEFAULT 0,
    -- لینک به حسابداری
    inventory_account_id UUID REFERENCES ledger_accounts(id),
    cogs_account_id      UUID REFERENCES ledger_accounts(id),
    revenue_account_id   UUID REFERENCES ledger_accounts(id),
    -- وضعیت
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_products_tenant ON products(tenant_id);
CREATE INDEX idx_products_category ON products(category_id);
CREATE INDEX idx_products_name ON products USING gin(to_tsvector('simple', name));

-- ── Warehouses ──────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS warehouses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    description TEXT,
    address     TEXT,
    manager_id  UUID, -- لینک به floating_subs (employee) — لیتر
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_warehouses_tenant ON warehouses(tenant_id);
-- Only ONE default warehouse per tenant
CREATE UNIQUE INDEX idx_warehouses_one_default
  ON warehouses(tenant_id) WHERE is_default = TRUE;

-- ── Stock Items (موجودی per product per warehouse) ──────────────────

-- این جدول cached state است. منبع truth جدول stock_movements است
CREATE TABLE IF NOT EXISTS stock_items (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id      UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    warehouse_id    UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    quantity        NUMERIC(20,4) NOT NULL DEFAULT 0,
    avg_cost        NUMERIC(20,4) NOT NULL DEFAULT 0,  -- moving average
    total_value     NUMERIC(20,4) NOT NULL DEFAULT 0,  -- = quantity * avg_cost
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, product_id, warehouse_id)
);
CREATE INDEX idx_stock_items_product ON stock_items(product_id);
CREATE INDEX idx_stock_items_warehouse ON stock_items(warehouse_id);

-- ── Inventory Documents (رسید/حواله/برگشت/...) ──────────────────────

CREATE TYPE inv_doc_type AS ENUM (
    'receipt',           -- رسید (ورود کالا — خرید، تولید، یا آغازین)
    'issue',             -- حواله (خروج کالا — فروش، مصرف، یا ضایعات)
    'transfer',          -- انتقال بین انبار
    'adjustment_in',     -- تعدیل افزایشی (مازاد انبارگردانی)
    'adjustment_out',    -- تعدیل کاهشی (کسری انبارگردانی)
    'return_in',         -- برگشت از فروش
    'return_out',        -- برگشت به تأمین‌کننده
    'opening'            -- موجودی آغازین
);

CREATE TYPE inv_doc_status AS ENUM ('draft', 'confirmed', 'voided');

CREATE TABLE IF NOT EXISTS inventory_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id  UUID NOT NULL REFERENCES fiscal_years(id),
    document_type   inv_doc_type NOT NULL,
    document_number INT NOT NULL, -- شماره ترتیبی per (tenant, fiscal_year, doc_type)
    status          inv_doc_status NOT NULL DEFAULT 'draft',
    document_date   DATE NOT NULL,
    -- منبع (انبار مبدأ یا مقصد بسته به نوع سند)
    source_warehouse_id      UUID REFERENCES warehouses(id),
    destination_warehouse_id UUID REFERENCES warehouses(id),
    -- اطلاعات مرتبط
    reference         TEXT,         -- شماره فاکتور خرید/فروش
    counterparty_id   UUID,         -- لینک به floating_subs (مشتری/تأمین‌کننده)
    description       TEXT,
    -- لینک به سند حسابداری ساخته شده
    journal_entry_id  UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    -- وضعیت
    confirmed_at      TIMESTAMPTZ,
    confirmed_by      UUID,
    voided_at         TIMESTAMPTZ,
    voided_by         UUID,
    void_reason       TEXT,
    -- بازرسی
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, fiscal_year_id, document_type, document_number)
);
CREATE INDEX idx_inv_docs_tenant ON inventory_documents(tenant_id);
CREATE INDEX idx_inv_docs_fy ON inventory_documents(fiscal_year_id);
CREATE INDEX idx_inv_docs_type ON inventory_documents(document_type);
CREATE INDEX idx_inv_docs_date ON inventory_documents(document_date);

-- ── Document Lines ──────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS inventory_document_lines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id     UUID NOT NULL REFERENCES inventory_documents(id) ON DELETE CASCADE,
    line_no         INT NOT NULL,
    product_id      UUID NOT NULL REFERENCES products(id),
    quantity        NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    unit_cost       NUMERIC(20,4) NOT NULL DEFAULT 0,  -- در رسید: قیمت خرید واحد
    total_cost      NUMERIC(20,4) NOT NULL DEFAULT 0,  -- quantity * unit_cost
    description     TEXT,
    UNIQUE (document_id, line_no)
);
CREATE INDEX idx_inv_doc_lines_doc ON inventory_document_lines(document_id);
CREATE INDEX idx_inv_doc_lines_product ON inventory_document_lines(product_id);

-- ── Stock Movements (audit ledger of all stock changes) ─────────────

-- این جدول immutable است: هر تغییر در موجودی یک ردیف ثابت می‌سازد
CREATE TYPE stock_movement_type AS ENUM (
    'in',   -- ورود
    'out',  -- خروج
    'transfer_in', 'transfer_out',
    'adjustment_in', 'adjustment_out',
    'opening'
);

CREATE TABLE IF NOT EXISTS stock_movements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    document_id     UUID NOT NULL REFERENCES inventory_documents(id) ON DELETE CASCADE,
    document_line_id UUID REFERENCES inventory_document_lines(id) ON DELETE CASCADE,
    movement_type   stock_movement_type NOT NULL,
    movement_date   DATE NOT NULL,
    product_id      UUID NOT NULL REFERENCES products(id),
    warehouse_id    UUID NOT NULL REFERENCES warehouses(id),
    -- مقدار: مثبت برای ورود، منفی برای خروج (یا همیشه مثبت + type)
    quantity        NUMERIC(20,4) NOT NULL,
    unit_cost       NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_cost      NUMERIC(20,4) NOT NULL DEFAULT 0,
    -- snapshot از مانده بعد از این حرکت (برای quick query)
    balance_after_qty   NUMERIC(20,4) NOT NULL DEFAULT 0,
    balance_after_value NUMERIC(20,4) NOT NULL DEFAULT 0,
    avg_cost_after      NUMERIC(20,4) NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_stock_movements_tenant ON stock_movements(tenant_id);
CREATE INDEX idx_stock_movements_doc ON stock_movements(document_id);
CREATE INDEX idx_stock_movements_product_warehouse ON stock_movements(product_id, warehouse_id);
CREATE INDEX idx_stock_movements_date ON stock_movements(movement_date);

-- ── Valuation Layers (برای FIFO) ────────────────────────────────────

-- هر ورود کالا یک لایه می‌سازد. خروج کالا لایه‌های قدیمی‌تر را consume می‌کند
CREATE TABLE IF NOT EXISTS valuation_layers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id      UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    warehouse_id    UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    -- مرجع به movement (هر لایه از یک ورود می‌آید)
    source_movement_id UUID NOT NULL REFERENCES stock_movements(id) ON DELETE CASCADE,
    -- مقادیر اولیه و باقی‌مانده
    original_quantity NUMERIC(20,4) NOT NULL,
    remaining_quantity NUMERIC(20,4) NOT NULL,
    unit_cost         NUMERIC(20,4) NOT NULL,
    layer_date        DATE NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_valuation_layers_product_warehouse
  ON valuation_layers(product_id, warehouse_id)
  WHERE remaining_quantity > 0;
CREATE INDEX idx_valuation_layers_date ON valuation_layers(layer_date);

-- ── Document numbering sequences ────────────────────────────────────

CREATE TABLE IF NOT EXISTS inv_document_sequences (
    tenant_id     UUID NOT NULL,
    fiscal_year_id UUID NOT NULL,
    document_type inv_doc_type NOT NULL,
    last_number   INT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, fiscal_year_id, document_type)
);

-- ── Permissions seeding for INV module ─────────────────────────────

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('inv:product:read',    'INV', 'product', 'read',    'مشاهده کالاها'),
  ('inv:product:create',  'INV', 'product', 'create',  'افزودن کالا'),
  ('inv:product:update',  'INV', 'product', 'update',  'ویرایش کالا'),
  ('inv:product:delete',  'INV', 'product', 'delete',  'حذف کالا'),
  ('inv:warehouse:read',  'INV', 'warehouse', 'read',  'مشاهده انبارها'),
  ('inv:warehouse:create','INV', 'warehouse', 'create','افزودن انبار'),
  ('inv:warehouse:update','INV', 'warehouse', 'update','ویرایش انبار'),
  ('inv:warehouse:delete','INV', 'warehouse', 'delete','حذف انبار'),
  ('inv:receipt:read',    'INV', 'receipt', 'read',    'مشاهده رسیدها'),
  ('inv:receipt:create',  'INV', 'receipt', 'create',  'ثبت رسید'),
  ('inv:receipt:confirm', 'INV', 'receipt', 'confirm', 'قطعی کردن رسید'),
  ('inv:issue:read',      'INV', 'issue', 'read',      'مشاهده حواله‌ها'),
  ('inv:issue:create',    'INV', 'issue', 'create',    'ثبت حواله'),
  ('inv:issue:confirm',   'INV', 'issue', 'confirm',   'قطعی کردن حواله'),
  ('inv:stock:read',      'INV', 'stock', 'read',      'مشاهده موجودی'),
  ('inv:report:view',     'INV', 'report', 'view',     'مشاهده گزارش‌های انبار')
ON CONFLICT (code) DO NOTHING;
