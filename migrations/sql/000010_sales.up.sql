-- ════════════════════════════════════════════════════════════════════
-- Migration 000010: Sales module
-- ════════════════════════════════════════════════════════════════════

-- ── Module registry backfill ────────────────────────────────────────
-- Some older databases only have the short legacy codes from 000001
-- (for example SAL), while later migrations use normalized module codes
-- such as SALES, PURCHASES, TREASURY, and MOADIAN.
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('SALES',        'فروش',              'فاکتور، مشتریان، وصول',              3, TRUE),
  ('PURCHASES',    'خرید',              'تامین‌کنندگان، فاکتور و پرداخت خرید', 4, TRUE),
  ('TREASURY',     'خزانه‌داری',        'صندوق، بانک، چک و مغایرت بانکی',      5, TRUE),
  ('MOADIAN',      'سامانه مؤدیان',     'ارسال و پیگیری صورتحساب مالیاتی',     6, TRUE),
  ('SUBSCRIPTION', 'اشتراک',            'پلن‌ها، اشتراک و پرداخت‌ها',          7, TRUE),
  ('TENANT',       'مدیریت شرکت',       'تنظیمات، اعضا و نقش‌های شرکت',        8, TRUE),
  ('ADMIN',        'مدیریت سیستم',      'مدیریت کلان سیستم',                   9, TRUE)
ON CONFLICT (code) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  sort_order = EXCLUDED.sort_order,
  is_active = EXCLUDED.is_active;

-- ── Customer (مشتری) ────────────────────────────────────────────────
-- لینک به floating_subs برای حسابداری دریافتنی

CREATE TABLE IF NOT EXISTS customers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code                TEXT NOT NULL,
    name                TEXT NOT NULL,
    -- نوع مشتری
    customer_type       TEXT NOT NULL DEFAULT 'person', -- person, company
    -- اطلاعات تماس
    phone               TEXT,
    email               TEXT,
    address             TEXT,
    postal_code         TEXT,
    city                TEXT,
    -- شناسایی مالیاتی
    national_id         TEXT,    -- شماره ملی / کد اقتصادی
    tax_id              TEXT,    -- شناسه ملی شرکت
    economic_code       TEXT,    -- کد اقتصادی
    -- اعتبار
    credit_limit        NUMERIC(20,2) NOT NULL DEFAULT 0,
    payment_terms_days  INT NOT NULL DEFAULT 0, -- روز مهلت پرداخت
    -- لینک به حسابداری
    receivable_account_id UUID REFERENCES ledger_accounts(id),
    floating_sub_id       UUID, -- لینک به floating_subs (یا خودش create می‌شود)
    -- وضعیت
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_customers_tenant ON customers(tenant_id);
CREATE INDEX idx_customers_name ON customers(tenant_id, name);
CREATE INDEX idx_customers_phone ON customers(phone) WHERE phone IS NOT NULL;

-- ── Sales Invoice ───────────────────────────────────────────────────

CREATE TYPE sales_doc_type AS ENUM (
    'quote',         -- پیش‌فاکتور
    'order',         -- سفارش
    'invoice',       -- فاکتور
    'return'         -- برگشت
);

CREATE TYPE sales_doc_status AS ENUM (
    'draft',         -- پیش‌نویس
    'confirmed',     -- ثبت شده
    'invoiced',     -- فاکتور شده (only for quote/order)
    'voided'         -- باطل
);

CREATE TABLE IF NOT EXISTS sales_documents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id      UUID NOT NULL REFERENCES fiscal_years(id),
    document_type       sales_doc_type NOT NULL,
    document_number     INT NOT NULL,
    status              sales_doc_status NOT NULL DEFAULT 'draft',
    document_date       DATE NOT NULL,
    due_date            DATE,
    -- مشتری
    customer_id         UUID NOT NULL REFERENCES customers(id),
    -- انبار مبدأ (برای invoice/return)
    warehouse_id        UUID REFERENCES warehouses(id),
    -- اطلاعات کلی
    reference           TEXT,
    description         TEXT,
    -- ارجاع به سند اصلی (برای return، یا برای فاکتور از سفارش)
    parent_document_id  UUID REFERENCES sales_documents(id),
    -- محاسبات مالی
    subtotal            NUMERIC(20,2) NOT NULL DEFAULT 0, -- جمع قبل مالیات و تخفیف
    discount_amount     NUMERIC(20,2) NOT NULL DEFAULT 0, -- تخفیف کل
    tax_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount        NUMERIC(20,2) NOT NULL DEFAULT 0, -- subtotal - discount + tax
    -- وضعیت پرداخت (فقط برای invoice)
    paid_amount         NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- لینک به اسناد ساخته شده
    journal_entry_id    UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    inventory_doc_id    UUID REFERENCES inventory_documents(id) ON DELETE SET NULL,
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    -- زمان‌ها
    confirmed_at        TIMESTAMPTZ,
    confirmed_by        UUID,
    voided_at           TIMESTAMPTZ,
    voided_by           UUID,
    void_reason         TEXT,
    -- بازرسی
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, fiscal_year_id, document_type, document_number)
);
CREATE INDEX idx_sales_docs_tenant ON sales_documents(tenant_id);
CREATE INDEX idx_sales_docs_fy ON sales_documents(fiscal_year_id);
CREATE INDEX idx_sales_docs_customer ON sales_documents(customer_id);
CREATE INDEX idx_sales_docs_date ON sales_documents(document_date);
CREATE INDEX idx_sales_docs_status ON sales_documents(status);

-- ── Sales Lines ─────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS sales_document_lines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id     UUID NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    line_no         INT NOT NULL,
    product_id      UUID NOT NULL REFERENCES products(id),
    quantity        NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    unit_price      NUMERIC(20,2) NOT NULL,
    -- تخفیف ردیفی (مبلغ یا درصد - یکی استفاده می‌شود)
    discount_pct    NUMERIC(5,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- مالیات
    tax_rate        NUMERIC(5,2) NOT NULL DEFAULT 0,
    tax_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- محاسبات (همه با مالیات و تخفیف)
    line_subtotal   NUMERIC(20,2) NOT NULL DEFAULT 0, -- quantity * unit_price
    line_total      NUMERIC(20,2) NOT NULL DEFAULT 0, -- subtotal - discount + tax
    description     TEXT,
    UNIQUE (document_id, line_no)
);
CREATE INDEX idx_sales_lines_doc ON sales_document_lines(document_id);
CREATE INDEX idx_sales_lines_product ON sales_document_lines(product_id);

-- ── Payments (دریافت‌های مشتریان) ────────────────────────────────────

CREATE TYPE payment_method AS ENUM ('cash', 'card', 'cheque', 'bank_transfer', 'online');

CREATE TABLE IF NOT EXISTS sales_payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id      UUID NOT NULL REFERENCES fiscal_years(id),
    payment_number      INT NOT NULL,
    payment_date        DATE NOT NULL,
    customer_id         UUID NOT NULL REFERENCES customers(id),
    -- اگر برای فاکتور خاص: ID فاکتور
    sales_document_id   UUID REFERENCES sales_documents(id),
    -- اطلاعات پرداخت
    method              payment_method NOT NULL,
    amount              NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    reference           TEXT, -- شماره چک، شماره تراکنش
    description         TEXT,
    -- حساب صندوق/بانک مقصد
    cash_account_id     UUID REFERENCES ledger_accounts(id),
    -- لینک به سند حسابداری
    journal_entry_id    UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    -- وضعیت
    status              sales_doc_status NOT NULL DEFAULT 'confirmed', -- پرداخت‌ها معمولاً directly confirmed
    voided_at           TIMESTAMPTZ,
    voided_by           UUID,
    void_reason         TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, fiscal_year_id, payment_number)
);
CREATE INDEX idx_sales_payments_tenant ON sales_payments(tenant_id);
CREATE INDEX idx_sales_payments_customer ON sales_payments(customer_id);
CREATE INDEX idx_sales_payments_invoice ON sales_payments(sales_document_id);

-- ── Sequences ───────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS sales_document_sequences (
    tenant_id     UUID NOT NULL,
    fiscal_year_id UUID NOT NULL,
    document_type sales_doc_type NOT NULL,
    last_number   INT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, fiscal_year_id, document_type)
);

CREATE TABLE IF NOT EXISTS sales_payment_sequences (
    tenant_id     UUID NOT NULL,
    fiscal_year_id UUID NOT NULL,
    last_number   INT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, fiscal_year_id)
);

-- ── Sales Settings ──────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS sales_settings (
    tenant_id                 UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    default_warehouse_id      UUID REFERENCES warehouses(id),
    default_receivable_account_id UUID REFERENCES ledger_accounts(id),
    default_revenue_account_id    UUID REFERENCES ledger_accounts(id),
    default_tax_payable_account_id UUID REFERENCES ledger_accounts(id),
    default_discount_account_id  UUID REFERENCES ledger_accounts(id),
    default_cash_account_id      UUID REFERENCES ledger_accounts(id),
    -- Behavior
    default_tax_rate          NUMERIC(5,2) NOT NULL DEFAULT 9.00, -- ٪
    auto_post_journal         BOOLEAN NOT NULL DEFAULT TRUE,
    auto_create_inventory_doc BOOLEAN NOT NULL DEFAULT TRUE, -- خودکار حواله انبار بسازد
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Permissions ─────────────────────────────────────────────────────

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('sales:customer:read',   'SALES', 'customer', 'read',   'مشاهده مشتریان'),
  ('sales:customer:create', 'SALES', 'customer', 'create', 'افزودن مشتری'),
  ('sales:customer:update', 'SALES', 'customer', 'update', 'ویرایش مشتری'),
  ('sales:customer:delete', 'SALES', 'customer', 'delete', 'حذف مشتری'),
  ('sales:quote:read',    'SALES', 'quote',   'read',   'مشاهده پیش‌فاکتورها'),
  ('sales:quote:create',  'SALES', 'quote',   'create', 'ساخت پیش‌فاکتور'),
  ('sales:order:read',    'SALES', 'order',   'read',   'مشاهده سفارش‌ها'),
  ('sales:order:create',  'SALES', 'order',   'create', 'ثبت سفارش'),
  ('sales:invoice:read',   'SALES', 'invoice', 'read',   'مشاهده فاکتورها'),
  ('sales:invoice:create', 'SALES', 'invoice', 'create', 'ثبت فاکتور'),
  ('sales:invoice:confirm','SALES', 'invoice', 'confirm','تأیید فاکتور'),
  ('sales:invoice:void',   'SALES', 'invoice', 'void',   'ابطال فاکتور'),
  ('sales:payment:read',   'SALES', 'payment', 'read',   'مشاهده دریافت‌ها'),
  ('sales:payment:create', 'SALES', 'payment', 'create', 'ثبت دریافت'),
  ('sales:report:view',    'SALES', 'report',  'view',   'مشاهده گزارش‌های فروش'),
  ('sales:settings:manage','SALES', 'settings','manage', 'تنظیمات فروش')
ON CONFLICT (code) DO NOTHING;
