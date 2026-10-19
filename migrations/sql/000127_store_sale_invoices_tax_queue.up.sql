-- 000127_store_sale_invoices_tax_queue
--
-- فاکتور فروش (فروشگاه) + صف عمومی سامانه مالیاتی.
-- فروش مالک سند حسابداری است: حواله‌ی انبار فقط اثر موجودی دارد (نوع سیستمی بدون سند)،
-- بهای تمام‌شده را Inventory حساب می‌کند و فروش آن را در همان یک سند ثبت می‌کند.

-- ── Inventory: نوع سیستمی «حواله‌ی فروش» (بدون سند حسابداری خود) ──
INSERT INTO inventory_transaction_types (code, title, direction, requires_accounting, requires_counterparty, is_active, is_system, sort_order)
VALUES ('INV_I_STORE_SALE', 'حواله‌ی فروش', 'issue', FALSE, FALSE, TRUE, TRUE, 5)
ON CONFLICT (code) DO NOTHING;

-- ── Accounting: سند «فاکتور فروش» در گروه اسناد فروشگاه ──
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('STORE_SALE_GOODS',      'amount', 'فروش کالا',            'خالص ردیف‌های کالا + سهم اضافات منهای سهم کسورات', TRUE),
    ('STORE_SALE_SERVICES',   'amount', 'فروش خدمات',           'خالص ردیف‌های خدمات + سهم اضافات منهای سهم کسورات', TRUE),
    ('STORE_SALE_VAT',        'amount', 'ارزش افزوده‌ی فروش',   'مالیات و عوارض ارزش افزوده‌ی فاکتور فروش', TRUE),
    ('STORE_SALE_RECEIVABLE', 'amount', 'مبلغ نهایی فروش',      'طلب از طرف حساب (مبلغ نهایی فاکتور)', TRUE),
    ('STORE_SALE_COST',       'amount', 'بهای تمام‌شده‌ی فروش', 'بهای کالای فروخته‌شده — محاسبه‌شده توسط Inventory در حواله‌ها', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT 'STORE_SALE_INVOICE', 'فاکتور فروش', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active', id
  FROM posting_document_groups WHERE code = 'STORE';

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, f.key = 'STORE_PARTY_TAFS', x.seq
  FROM posting_document_types d, posting_field_definitions f,
       (VALUES ('STORE_PARTY_TAFS', 1), ('STORE_SALE_GOODS', 2), ('STORE_SALE_SERVICES', 3), ('STORE_SALE_VAT', 4),
               ('STORE_SALE_RECEIVABLE', 5), ('STORE_SALE_COST', 6)) AS x(key, seq)
 WHERE d.code = 'STORE_SALE_INVOICE' AND f.key = x.key;

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, a.id, x.side, x.moen, x.src, CASE WHEN x.src = 'from_request' THEN t.id END, TRUE
  FROM posting_document_types d
  JOIN posting_field_definitions t ON t.key = 'STORE_PARTY_TAFS'
  JOIN (VALUES (1, 'طلب از طرف حساب بابت فروش',   'STORE_SALE_RECEIVABLE', 'debit',  '10301', 'from_request'),
               (2, 'فروش کالا',                   'STORE_SALE_GOODS',      'credit', '60101', 'none'),
               (3, 'درآمد خدمات',                 'STORE_SALE_SERVICES',   'credit', '60102', 'none'),
               (4, 'ارزش افزوده‌ی فروش',           'STORE_SALE_VAT',        'credit', '30302', 'none'),
               (5, 'بهای تمام‌شده‌ی کالای فروش‌رفته', 'STORE_SALE_COST',       'debit',  '70101', 'none'),
               (6, 'خروج موجودی کالا',            'STORE_SALE_COST',       'credit', '10501', 'none'))
       AS x(seq, title, amount_key, side, moen, src) ON TRUE
  JOIN posting_field_definitions a ON a.key = x.amount_key
 WHERE d.code = 'STORE_SALE_INVOICE';

-- ── Store: فاکتور فروش ──
CREATE TABLE sale_invoices (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id           UUID NOT NULL REFERENCES fiscal_years(id),
    invoice_number           BIGINT NOT NULL,
    invoice_date             DATE NOT NULL,
    party_id                 UUID NOT NULL REFERENCES parties(id),
    settlement_type          VARCHAR(10) NOT NULL,
    default_warehouse_id     UUID REFERENCES warehouses(id),  -- فقط پیش‌فرض ردیف‌های تازه‌ی کالا
    vat_enabled              BOOLEAN NOT NULL DEFAULT FALSE,
    send_to_taxpayer_system  BOOLEAN NOT NULL DEFAULT FALSE,  -- ورود به صف سامانه‌ی مودیان (نه ارسال فوری)
    description              TEXT,
    gross_total              NUMERIC(20, 2) NOT NULL DEFAULT 0,
    line_discount_total      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    lines_net_total          NUMERIC(20, 2) NOT NULL DEFAULT 0,
    additions_total          NUMERIC(20, 2) NOT NULL DEFAULT 0,
    deductions_total         NUMERIC(20, 2) NOT NULL DEFAULT 0,
    vat_total                NUMERIC(20, 2) NOT NULL DEFAULT 0,
    final_amount             NUMERIC(20, 2) NOT NULL DEFAULT 0,
    cost_total               NUMERIC(20, 4) NOT NULL DEFAULT 0,  -- از Inventory (حواله‌ها)
    line_count               INT NOT NULL DEFAULT 0,
    attachment_key           TEXT,
    attachment_name          VARCHAR(255),
    attachment_type          VARCHAR(100),
    attachment_size          INT,
    voucher_id               UUID,
    client_request_id        UUID,
    created_by               UUID,
    updated_by               UUID,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT sale_invoices_number_unique UNIQUE (tenant_id, invoice_number),
    CONSTRAINT sale_invoices_request_unique UNIQUE (tenant_id, client_request_id),
    CONSTRAINT sale_invoices_settlement CHECK (settlement_type IN ('cash', 'credit', 'mixed')),
    CONSTRAINT sale_invoices_final_non_negative CHECK (final_amount >= 0)
);
CREATE INDEX idx_sale_invoices_tenant_date ON sale_invoices (tenant_id, invoice_date DESC);
CREATE INDEX idx_sale_invoices_party ON sale_invoices (tenant_id, party_id);

CREATE TABLE sale_invoice_lines (LIKE purchase_invoice_lines INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
ALTER TABLE sale_invoice_lines
    ADD PRIMARY KEY (id),
    ADD CONSTRAINT sale_lines_invoice_fk FOREIGN KEY (invoice_id) REFERENCES sale_invoices(id) ON DELETE CASCADE,
    ADD CONSTRAINT sale_lines_variant_fk FOREIGN KEY (variant_id) REFERENCES product_variants(id),
    ADD CONSTRAINT sale_lines_warehouse_fk FOREIGN KEY (warehouse_id) REFERENCES warehouses(id),
    ADD CONSTRAINT sale_lines_unit_fk FOREIGN KEY (unit_id) REFERENCES units(id),
    ADD CONSTRAINT sale_lines_service_fk FOREIGN KEY (service_id) REFERENCES services(id),
    ADD CONSTRAINT sale_lines_unique_no UNIQUE (invoice_id, line_no);

CREATE TABLE sale_invoice_charges (LIKE purchase_invoice_charges INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
ALTER TABLE sale_invoice_charges
    ADD PRIMARY KEY (id),
    ADD CONSTRAINT sale_charges_invoice_fk FOREIGN KEY (invoice_id) REFERENCES sale_invoices(id) ON DELETE CASCADE;
CREATE INDEX idx_sale_charges_invoice ON sale_invoice_charges (invoice_id);

-- حواله‌های انبار هر فاکتور (یکی برای هر انبار) و بهای تمام‌شده‌ی برگشتی Inventory
CREATE TABLE sale_invoice_issues (
    invoice_id     UUID NOT NULL REFERENCES sale_invoices(id) ON DELETE CASCADE,
    warehouse_id   UUID NOT NULL REFERENCES warehouses(id),
    transaction_id UUID NOT NULL REFERENCES inventory_transactions(id),
    cost           NUMERIC(20, 4) NOT NULL DEFAULT 0,
    PRIMARY KEY (invoice_id, warehouse_id)
);

-- ترجیحات کاربر در هر شرکت (کلید-مقدار؛ مثلاً آخرین انتخاب «ارسال به سامانه مودیان»)
CREATE TABLE user_preferences (
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key        VARCHAR(100) NOT NULL,
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, user_id, key)
);

-- ── سامانه مالیاتی: صف عمومی صورتحساب‌ها (مدرک مبدأ عمومی: فاکتور فروش، و بعداً برگشت از فروش) ──
CREATE TABLE tax_submissions (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    source_type            VARCHAR(30) NOT NULL,      -- SALE_INVOICE | SALE_RETURN (آینده)
    source_id              UUID NOT NULL,
    source_number          VARCHAR(50) NOT NULL,
    source_date            DATE NOT NULL,
    party_name             VARCHAR(300) NOT NULL,
    total_amount           NUMERIC(20, 2) NOT NULL,
    tax_amount             NUMERIC(20, 2) NOT NULL,
    document               JSONB NOT NULL,             -- نسخه‌ی عمومی سند (طرف حساب، ردیف‌ها، مبالغ) — نه payload رسمی
    status                 VARCHAR(20) NOT NULL DEFAULT 'ready',
    official_reference     VARCHAR(100),               -- شناسه‌های رسمی فقط از پاسخ سامانه
    official_tax_id        VARCHAR(50),
    official_status        VARCHAR(100),
    submitted_at           TIMESTAMPTZ,
    last_inquiry_at        TIMESTAMPTZ,
    last_response_code     VARCHAR(50),
    last_response_message  TEXT,
    retry_count            INT NOT NULL DEFAULT 0,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tax_submissions_source_unique UNIQUE (tenant_id, source_type, source_id),
    CONSTRAINT tax_submissions_status CHECK (status IN ('ready', 'sending', 'submitted', 'accepted', 'rejected', 'send_error', 'withdrawn'))
);
CREATE INDEX idx_tax_submissions_queue ON tax_submissions (tenant_id, status, source_date DESC);

-- گزارش هر تلاش ارسال/استعلام (بدون اطلاعات محرمانه)
CREATE TABLE tax_submission_attempts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id       UUID NOT NULL REFERENCES tax_submissions(id) ON DELETE CASCADE,
    kind                VARCHAR(10) NOT NULL,        -- send | inquiry | validate
    attempted_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    result              VARCHAR(20) NOT NULL,
    response_code       VARCHAR(50),
    response_message    TEXT,
    tracking_reference  VARCHAR(100),
    user_id             UUID
);
CREATE INDEX idx_tax_attempts_submission ON tax_submission_attempts (submission_id, attempted_at DESC);

-- ── دسترسی‌ها ──
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:sale:read',   'SAL', 'sale', 'read',   'مشاهده فاکتورهای فروش'),
    (gen_random_uuid(), 'store:sale:create', 'SAL', 'sale', 'create', 'ثبت فاکتور فروش'),
    (gen_random_uuid(), 'store:sale:update', 'SAL', 'sale', 'update', 'ویرایش فاکتور فروش'),
    (gen_random_uuid(), 'store:sale:delete', 'SAL', 'sale', 'delete', 'حذف فاکتور فروش')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN permissions np ON np.code = 'store:sale:' || op.action
 WHERE op.code LIKE 'sales:invoice:%' OR op.code LIKE 'store:party:%'
ON CONFLICT DO NOTHING;
