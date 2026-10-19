-- 000109_inventory_transactions
--
-- رسید و حواله‌ی انبار با یک مدل مشترک (InventoryTransaction) و اتصال
-- قرارداد-محور به موتور ثبت سند حسابداری. جایگزین کامل مدل قدیمی اسناد انبار
-- (inventory_documents با enum ثابت و پل قدیمی حسابداری). انتقال بین انبارها
-- در کار جدا روی همین مدل ساخته می‌شود.
--
--   نوع عملیات (سراسری، پنل پلتفرم) ── جهت: رسید / حواله
--        └── نوع سند حسابداری ── قرارداد (کلیدهای مبلغ و تفصیلی)
--                 └── نگاشت انبار: کلید قرارداد ← منبع مقدار (فهرست بسته)
--
-- انبار هیچ حسابی انتخاب نمی‌کند؛ فقط مبالغ و تفصیلی‌های قرارداد را می‌سازد.

-- ── ۱. حذف مدل قدیمی (داده‌ی آزمایشی) ───────────────────────────────
DELETE FROM stock_movements;
DELETE FROM stock_items;
DELETE FROM stock_count_lines;
DELETE FROM stock_counts;
DROP TABLE IF EXISTS inventory_document_lines CASCADE;
DROP TABLE IF EXISTS inventory_documents CASCADE;
DROP TABLE IF EXISTS inv_document_sequences CASCADE;
DROP TYPE IF EXISTS inv_doc_type;
DROP TYPE IF EXISTS inv_doc_status;
-- ستون‌های ارجاع فروش و خرید به سند قدیمی (ماژول‌هایی که بعداً بازنویسی می‌شوند)
ALTER TABLE sales_documents DROP COLUMN IF EXISTS inventory_doc_id;
ALTER TABLE purchase_documents DROP COLUMN IF EXISTS inventory_doc_id;
-- تنظیمات انبار: حساب‌ها را قالب‌های موتور ثبت تعیین می‌کنند، نه انبار
ALTER TABLE inventory_settings
    DROP COLUMN IF EXISTS default_inventory_account_id,
    DROP COLUMN IF EXISTS default_cogs_account_id,
    DROP COLUMN IF EXISTS default_revenue_account_id,
    DROP COLUMN IF EXISTS default_purchase_payable_account_id,
    DROP COLUMN IF EXISTS default_sales_receivable_account_id,
    DROP COLUMN IF EXISTS default_cash_account_id,
    DROP COLUMN IF EXISTS default_inventory_gain_account_id,
    DROP COLUMN IF EXISTS default_inventory_loss_account_id,
    DROP COLUMN IF EXISTS auto_post_journal,
    DROP COLUMN IF EXISTS require_counterparty;

-- تفصیلی انبار (منبع WAREHOUSE_ACCOUNTING_DETAIL)؛ ساخت خودکار در کار بعدی
ALTER TABLE warehouses ADD COLUMN IF NOT EXISTS accounting_detail_id UUID REFERENCES tafsili_accounts(id);

-- ── ۲. نوع عملیات و نگاشت حسابداری (سراسری) ─────────────────────────
CREATE TYPE inv_direction AS ENUM ('receipt', 'issue');
CREATE TYPE inv_value_source AS ENUM (
    'DOCUMENT_TOTAL_COST', 'DOCUMENT_TOTAL_QUANTITY',
    'COUNTERPARTY_ACCOUNTING_DETAIL', 'PROJECT_ACCOUNTING_DETAIL', 'WAREHOUSE_ACCOUNTING_DETAIL'
);

CREATE TABLE inventory_transaction_types (
    id                           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                         VARCHAR(60) NOT NULL UNIQUE CHECK (code ~ '^[A-Z][A-Z0-9_]*$'),
    title                        VARCHAR(100) NOT NULL CHECK (btrim(title) <> ''),
    direction                    inv_direction NOT NULL,
    accounting_document_type_id  UUID REFERENCES posting_document_types(id),
    requires_accounting          BOOLEAN NOT NULL DEFAULT TRUE,
    requires_counterparty        BOOLEAN NOT NULL DEFAULT FALSE,
    requires_project             BOOLEAN NOT NULL DEFAULT FALSE,
    is_active                    BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order                   INT NOT NULL DEFAULT 0,
    created_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (NOT requires_accounting OR accounting_document_type_id IS NOT NULL)
);
CREATE INDEX idx_inv_tx_types_direction ON inventory_transaction_types (direction, sort_order) WHERE is_active;

CREATE TABLE inventory_accounting_mappings (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_type_id UUID NOT NULL REFERENCES inventory_transaction_types(id) ON DELETE CASCADE,
    posting_field_id    UUID NOT NULL REFERENCES posting_field_definitions(id),
    value_source        inv_value_source NOT NULL,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (transaction_type_id, posting_field_id)
);

-- ── ۳. سند، ردیف، سریال‌ها ──────────────────────────────────────────
CREATE TYPE inv_tx_status AS ENUM ('draft', 'finalized', 'cancelled');
CREATE TYPE inv_counterparty_kind AS ENUM ('customer', 'supplier');

CREATE TABLE inventory_transactions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id      UUID NOT NULL REFERENCES fiscal_years(id),
    transaction_type_id UUID NOT NULL REFERENCES inventory_transaction_types(id),
    direction           inv_direction NOT NULL, -- از نوع، برای کوئری و علامت حرکت
    transaction_number  INT NOT NULL,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id),
    document_date       DATE NOT NULL,
    status              inv_tx_status NOT NULL DEFAULT 'draft',
    description         TEXT NOT NULL DEFAULT '',
    counterparty_kind   inv_counterparty_kind,
    counterparty_id     UUID,
    project_detail_id   UUID REFERENCES tafsili_accounts(id), -- پروژه = تفصیلی از نوع «پروژه»
    total_quantity      NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_cost          NUMERIC(20,4) NOT NULL DEFAULT 0,
    voucher_id          UUID,          -- سند حسابداری موقتِ ساخته‌شده هنگام قطعی‌سازی
    finalized_at        TIMESTAMPTZ,
    finalized_by        UUID,
    cancelled_at        TIMESTAMPTZ,
    cancelled_by        UUID,
    cancel_reason       TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by          UUID,
    UNIQUE (tenant_id, fiscal_year_id, direction, transaction_number),
    CHECK ((counterparty_kind IS NULL) = (counterparty_id IS NULL))
);
CREATE INDEX idx_inv_tx_list ON inventory_transactions (tenant_id, document_date DESC, transaction_number DESC);

CREATE TABLE inv_transaction_sequences (
    tenant_id      UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    direction      inv_direction NOT NULL,
    last_number    INT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, fiscal_year_id, direction)
);

CREATE TABLE inventory_transaction_lines (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id    UUID NOT NULL REFERENCES inventory_transactions(id) ON DELETE CASCADE,
    line_no           INT NOT NULL,
    variant_id        UUID NOT NULL REFERENCES product_variants(id),
    unit_id           UUID NOT NULL REFERENCES units(id),     -- واحد ورود (اصلی یا فرعی)
    conversion_factor NUMERIC(20,6) NOT NULL CHECK (conversion_factor > 0), -- عکس فوری از واحد کالا
    quantity          NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    base_quantity     NUMERIC(20,4) NOT NULL CHECK (base_quantity > 0),
    unit_cost         NUMERIC(20,4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0), -- بها برای «یک واحد ورود»
    total_cost        NUMERIC(20,4) NOT NULL DEFAULT 0 CHECK (total_cost >= 0),
    -- بچ: در رسید شماره و تاریخ‌ها (هنگام قطعی‌سازی ساخته/پیدا می‌شود)، در حواله بچ موجود
    batch_number      VARCHAR(100),
    production_date   DATE,
    expiration_date   DATE,
    batch_id          UUID REFERENCES inventory_batches(id),
    description       TEXT NOT NULL DEFAULT '',
    UNIQUE (transaction_id, line_no)
);
CREATE INDEX idx_inv_tx_lines_tx ON inventory_transaction_lines (transaction_id);
CREATE INDEX idx_inv_tx_lines_variant ON inventory_transaction_lines (variant_id);

CREATE TABLE inventory_transaction_line_serials (
    line_id       UUID NOT NULL REFERENCES inventory_transaction_lines(id) ON DELETE CASCADE,
    serial_number VARCHAR(100) NOT NULL CHECK (btrim(serial_number) <> ''),
    PRIMARY KEY (line_id, serial_number)
);

-- سریال: انبار فعلی (null = بیرون از انبار)
ALTER TABLE inventory_serials ADD COLUMN IF NOT EXISTS warehouse_id UUID REFERENCES warehouses(id);

-- ── ۴. حرکت انبار: به سند و ردیف تازه ───────────────────────────────
ALTER TABLE stock_movements
    DROP COLUMN IF EXISTS document_id,
    DROP COLUMN IF EXISTS document_line_id,
    -- حرکت جزئی از سند است؛ سند قطعی فقط از راه حذف سال مالی حذف می‌شود
    ADD COLUMN transaction_id      UUID NOT NULL REFERENCES inventory_transactions(id) ON DELETE CASCADE,
    ADD COLUMN transaction_line_id UUID REFERENCES inventory_transaction_lines(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_stock_movements_wh_variant ON stock_movements (warehouse_id, variant_id, movement_date);
CREATE INDEX IF NOT EXISTS idx_stock_movements_tx ON stock_movements (transaction_id);
CREATE INDEX IF NOT EXISTS idx_stock_movements_batch ON stock_movements (batch_id) WHERE batch_id IS NOT NULL;

-- انبارگردانی: فزونی و کسری به‌صورت رسید و حواله‌ی واقعی
ALTER TABLE stock_counts
    DROP COLUMN IF EXISTS adjustment_in_doc_id,
    DROP COLUMN IF EXISTS adjustment_out_doc_id,
    ADD COLUMN surplus_transaction_id  UUID REFERENCES inventory_transactions(id) ON DELETE SET NULL,
    ADD COLUMN shortage_transaction_id UUID REFERENCES inventory_transactions(id) ON DELETE SET NULL;

-- ── ۵. داده‌ی پایه: فیلدهای قرارداد، انواع سند حسابداری، انواع عملیات ──
-- ردیف‌های قالب (کدام معین بدهکار/بستانکار) را حسابدار در پنل قالب‌ها تعریف
-- و فعال می‌کند؛ تا آن زمان قطعی‌سازی با خطای دقیق موتور ثبت رد می‌شود.
INSERT INTO posting_field_definitions (key, field_type, title, description) VALUES
    ('INVENTORY_VALUE', 'amount', 'ارزش انبار', 'جمع بهای تمام‌شده‌ی ردیف‌های سند انبار'),
    ('COUNTERPARTY_DETAIL', 'detail', 'تفصیلی طرف مقابل', 'تفصیلی شخص (مشتری یا تأمین‌کننده) در سند انبار'),
    ('PROJECT_DETAIL', 'detail', 'تفصیلی پروژه', 'تفصیلی پروژه در سند انبار')
ON CONFLICT (key) DO NOTHING;

CREATE TEMP TABLE _types (code text, title text, dir inv_direction, cp bool, prj bool, ord int) ON COMMIT DROP;
INSERT INTO _types VALUES
    ('INV_R_PRODUCTION',           'تولید محصولات',                'receipt', FALSE, FALSE, 10),
    ('INV_R_CONSIGNMENT_IN',       'امانی',                        'receipt', TRUE,  FALSE, 20),
    ('INV_R_RETURN_PRODUCTION',    'برگشت از خط تولید',            'receipt', FALSE, FALSE, 30),
    ('INV_R_RETURN_CONSUMPTION',   'برگشت از مصرف',                'receipt', FALSE, FALSE, 40),
    ('INV_R_SALES_RETURN',         'برگشت از فروش',                'receipt', TRUE,  FALSE, 50),
    ('INV_R_RETURN_CONSIGNED_OUT', 'برگشت از امانی نزد دیگران',    'receipt', TRUE,  FALSE, 60),
    ('INV_R_SURPLUS',              'فزونی انبار',                  'receipt', FALSE, FALSE, 70),
    ('INV_R_OPENING',              'موجودی اول دوره',              'receipt', FALSE, FALSE, 80),
    ('INV_R_SEMI_FINISHED',        'محصولات نیمه ساخته',           'receipt', FALSE, FALSE, 90),
    ('INV_R_PROJECT_RETURN',       'برگشت از مصرف پروژه',          'receipt', FALSE, TRUE,  100),
    ('INV_R_FROM_PROJECT',         'دریافت از پروژه',              'receipt', FALSE, TRUE,  110),
    ('INV_R_SCRAP',                'ضایعات',                       'receipt', FALSE, FALSE, 120),
    ('INV_R_OTHER',                'سایر',                         'receipt', FALSE, FALSE, 130),
    ('INV_I_CONSUMPTION',          'مصرف',                         'issue',   FALSE, FALSE, 10),
    ('INV_I_PROJECT_CONSUMPTION',  'مصرف پروژه',                   'issue',   FALSE, TRUE,  20),
    ('INV_I_SALE',                 'فروش',                         'issue',   TRUE,  FALSE, 30),
    ('INV_I_CONSIGNMENT_OUT',      'امانی',                        'issue',   TRUE,  FALSE, 40),
    ('INV_I_RETURN_CONSIGNED_IN',  'برگشت از امانی دیگران',        'issue',   TRUE,  FALSE, 50),
    ('INV_I_SAMPLE_GIFT',          'ارسال نمونه / هدیه',           'issue',   FALSE, FALSE, 60),
    ('INV_I_PURCHASE_RETURN',      'برگشت از خرید',                'issue',   TRUE,  FALSE, 70),
    ('INV_I_SHORTAGE',             'کسری انبار',                   'issue',   FALSE, FALSE, 80),
    ('INV_I_SEMI_FINISHED',        'محصولات نیمه ساخته',           'issue',   FALSE, FALSE, 90),
    ('INV_I_ASSET_DELIVERY',       'تحویل اموال',                  'issue',   FALSE, FALSE, 100),
    ('INV_I_SCRAP',                'ضایعات',                       'issue',   FALSE, FALSE, 110);

-- نوع سند حسابداری هم‌کد با نوع عملیات (پیش‌نویس، بدون ردیف قالب)
INSERT INTO posting_document_types (code, title, description_template, status)
SELECT t.code, CASE t.dir WHEN 'receipt' THEN 'رسید انبار — ' ELSE 'حواله انبار — ' END || t.title,
       CASE t.dir WHEN 'receipt' THEN 'رسید انبار ' ELSE 'حواله انبار ' END || t.title, 'draft'
  FROM _types t
ON CONFLICT (code) DO NOTHING;

-- قرارداد: ارزش انبار همیشه؛ تفصیلی طرف مقابل یا پروژه بر اساس نوع
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, TRUE, x.seq
  FROM _types t
  JOIN posting_document_types d ON d.code = t.code
  JOIN LATERAL (VALUES ('INVENTORY_VALUE', 1, TRUE), ('COUNTERPARTY_DETAIL', 2, t.cp), ('PROJECT_DETAIL', 3, t.prj)) AS x(key, seq, needed) ON x.needed
  JOIN posting_field_definitions f ON f.key = x.key
ON CONFLICT DO NOTHING;

INSERT INTO inventory_transaction_types (code, title, direction, accounting_document_type_id, requires_counterparty, requires_project, sort_order)
SELECT t.code, t.title, t.dir, d.id, t.cp, t.prj, t.ord
  FROM _types t JOIN posting_document_types d ON d.code = t.code
ON CONFLICT (code) DO NOTHING;

-- نگاشت: کلید قرارداد ← منبع مقدار
INSERT INTO inventory_accounting_mappings (transaction_type_id, posting_field_id, value_source)
SELECT it.id, f.id, (CASE f.key WHEN 'INVENTORY_VALUE' THEN 'DOCUMENT_TOTAL_COST'
                                WHEN 'COUNTERPARTY_DETAIL' THEN 'COUNTERPARTY_ACCOUNTING_DETAIL'
                                ELSE 'PROJECT_ACCOUNTING_DETAIL' END)::inv_value_source
  FROM inventory_transaction_types it
  JOIN posting_contract_fields c ON c.document_type_id = it.accounting_document_type_id
  JOIN posting_field_definitions f ON f.id = c.field_id
ON CONFLICT DO NOTHING;
