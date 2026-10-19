-- 000126_store_purchase_invoices
--
-- فاکتور خرید (ماژول فروشگاه). ثبت = فاکتور + رسید(های) انبار برای ردیف‌های کالا
-- (یک رسید برای هر انبار، از موتور Inventory) + سند حسابداری (از موتور سند Accounting)،
-- همه در یک تراکنش. خدمات وارد انبار نمی‌شوند. Store حساب انتخاب نمی‌کند: سرفصل‌ها
-- در قالب موتور سند است. اضافات/کسورات فاکتور به نسبت خالص ردیف‌ها سرشکن می‌شوند
-- (سهم کالا در بهای رسید و سرفصل موجودی؛ سهم خدمات در هزینه‌ی خدمات).

-- ── Inventory: نوع سیستمی «رسید خرید» (بدون سند حسابداری خود؛ سند را خرید می‌سازد) ──
INSERT INTO inventory_transaction_types (code, title, direction, requires_accounting, requires_counterparty, is_active, is_system, sort_order)
VALUES ('INV_R_STORE_PURCHASE', 'رسید خرید', 'receipt', FALSE, FALSE, TRUE, TRUE, 5)
ON CONFLICT (code) DO NOTHING;

-- ── Accounting: سند «فاکتور خرید» در گروه اسناد فروشگاه ──
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('STORE_PURCHASE_GOODS',    'amount', 'خرید کالا',          'خالص ردیف‌های کالا + سهم اضافات منهای سهم کسورات', TRUE),
    ('STORE_PURCHASE_SERVICES', 'amount', 'خرید خدمات',         'خالص ردیف‌های خدمات + سهم اضافات منهای سهم کسورات', TRUE),
    ('STORE_PURCHASE_VAT',      'amount', 'ارزش افزوده‌ی خرید', 'مالیات و عوارض ارزش افزوده‌ی فاکتور خرید', TRUE),
    ('STORE_PURCHASE_PAYABLE',  'amount', 'مبلغ نهایی خرید',    'بدهی به طرف حساب (مبلغ نهایی فاکتور)', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT 'STORE_PURCHASE_INVOICE', 'فاکتور خرید', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active', id
  FROM posting_document_groups WHERE code = 'STORE';

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, f.key = 'STORE_PARTY_TAFS', x.seq
  FROM posting_document_types d, posting_field_definitions f,
       (VALUES ('STORE_PARTY_TAFS', 1), ('STORE_PURCHASE_GOODS', 2), ('STORE_PURCHASE_SERVICES', 3),
               ('STORE_PURCHASE_VAT', 4), ('STORE_PURCHASE_PAYABLE', 5)) AS x(key, seq)
 WHERE d.code = 'STORE_PURCHASE_INVOICE' AND f.key = x.key;

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, a.id, x.side, x.moen, x.src, CASE WHEN x.src = 'from_request' THEN t.id END, TRUE
  FROM posting_document_types d
  JOIN posting_field_definitions t ON t.key = 'STORE_PARTY_TAFS'
  JOIN (VALUES (1, 'خرید کالا',                     'STORE_PURCHASE_GOODS',    'debit',  '10501', 'none'),
               (2, 'خرید خدمات',                    'STORE_PURCHASE_SERVICES', 'debit',  '70406', 'none'), -- سایر هزینه‌های توزیع و فروش (بدون الزام تفصیلی)
               (3, 'ارزش افزوده‌ی خرید',             'STORE_PURCHASE_VAT',      'debit',  '10603', 'none'),
               (4, 'بدهی به طرف حساب بابت خرید',    'STORE_PURCHASE_PAYABLE',  'credit', '30101', 'from_request'))
       AS x(seq, title, amount_key, side, moen, src) ON TRUE
  JOIN posting_field_definitions a ON a.key = x.amount_key
 WHERE d.code = 'STORE_PURCHASE_INVOICE';

-- ── Store: فاکتور خرید ──
CREATE TABLE purchase_invoices (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id          UUID NOT NULL REFERENCES fiscal_years(id),
    invoice_number          BIGINT NOT NULL,
    invoice_date            DATE NOT NULL,
    supplier_invoice_number VARCHAR(50),
    party_id                UUID NOT NULL REFERENCES parties(id),
    settlement_type         VARCHAR(10) NOT NULL,
    vat_enabled             BOOLEAN NOT NULL DEFAULT FALSE,
    description             TEXT,
    -- جمع‌ها (همیشه سمت سرور محاسبه می‌شوند)
    gross_total             NUMERIC(20, 2) NOT NULL DEFAULT 0,
    line_discount_total     NUMERIC(20, 2) NOT NULL DEFAULT 0,
    lines_net_total         NUMERIC(20, 2) NOT NULL DEFAULT 0,
    additions_total         NUMERIC(20, 2) NOT NULL DEFAULT 0,
    deductions_total        NUMERIC(20, 2) NOT NULL DEFAULT 0,
    vat_total               NUMERIC(20, 2) NOT NULL DEFAULT 0,
    final_amount            NUMERIC(20, 2) NOT NULL DEFAULT 0,
    line_count              INT NOT NULL DEFAULT 0,
    -- پیوست (یک فایل، از زیرساخت ذخیره‌سازی موجود)
    attachment_key          TEXT,
    attachment_name         VARCHAR(255),
    attachment_type         VARCHAR(100),
    attachment_size         INT,
    -- سند حسابداری (شناسه از نتیجه‌ی موتور سند؛ وضعیت همیشه از Accounting خوانده می‌شود)
    voucher_id              UUID,
    client_request_id       UUID,   -- جلوگیری از ثبت دوباره با ارسال تکراری
    created_by              UUID,
    updated_by              UUID,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT purchase_invoices_number_unique UNIQUE (tenant_id, invoice_number),
    CONSTRAINT purchase_invoices_request_unique UNIQUE (tenant_id, client_request_id),
    CONSTRAINT purchase_invoices_settlement CHECK (settlement_type IN ('cash', 'credit', 'mixed')),
    CONSTRAINT purchase_invoices_final_non_negative CHECK (final_amount >= 0)
);
CREATE INDEX idx_purchase_invoices_tenant_date ON purchase_invoices (tenant_id, invoice_date DESC);
CREATE INDEX idx_purchase_invoices_party ON purchase_invoices (tenant_id, party_id);
CREATE INDEX idx_purchase_invoices_supplier_no ON purchase_invoices (tenant_id, supplier_invoice_number);

CREATE TABLE purchase_invoice_lines (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id        UUID NOT NULL REFERENCES purchase_invoices(id) ON DELETE CASCADE,
    line_no           INT NOT NULL,
    line_type         VARCHAR(10) NOT NULL,          -- goods | service
    variant_id        UUID REFERENCES product_variants(id),
    warehouse_id      UUID REFERENCES warehouses(id),
    unit_id           UUID REFERENCES units(id),
    service_id        UUID REFERENCES services(id),
    item_code         VARCHAR(60) NOT NULL,          -- برای چاپ و فهرست (نسخه‌ی زمان ثبت)
    item_name         VARCHAR(300) NOT NULL,
    unit_name         VARCHAR(50) NOT NULL,
    quantity          NUMERIC(20, 4) NOT NULL,
    unit_price        NUMERIC(20, 2) NOT NULL,
    discount_percent  NUMERIC(7, 4) NOT NULL DEFAULT 0,
    discount_amount   NUMERIC(20, 2) NOT NULL DEFAULT 0,
    gross_amount      NUMERIC(20, 2) NOT NULL,
    net_amount        NUMERIC(20, 2) NOT NULL,
    allocated_charges NUMERIC(20, 2) NOT NULL DEFAULT 0, -- سهم اضافات منهای کسورات
    vat_rate          NUMERIC(7, 4) NOT NULL DEFAULT 0,
    vat_amount        NUMERIC(20, 2) NOT NULL DEFAULT 0,
    description       VARCHAR(300),
    CONSTRAINT purchase_lines_type CHECK (
        (line_type = 'goods' AND variant_id IS NOT NULL AND warehouse_id IS NOT NULL AND unit_id IS NOT NULL AND service_id IS NULL) OR
        (line_type = 'service' AND service_id IS NOT NULL AND variant_id IS NULL AND warehouse_id IS NULL AND unit_id IS NULL)),
    CONSTRAINT purchase_lines_quantity CHECK (quantity > 0),
    CONSTRAINT purchase_lines_price CHECK (unit_price >= 0),
    CONSTRAINT purchase_lines_discount CHECK (discount_amount >= 0 AND discount_amount <= gross_amount AND discount_percent BETWEEN 0 AND 100),
    CONSTRAINT purchase_lines_unique_no UNIQUE (invoice_id, line_no)
);
CREATE INDEX idx_purchase_lines_variant ON purchase_invoice_lines (variant_id) WHERE variant_id IS NOT NULL;

-- اضافات و کسورات چندردیفی
CREATE TABLE purchase_invoice_charges (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id  UUID NOT NULL REFERENCES purchase_invoices(id) ON DELETE CASCADE,
    kind        VARCHAR(10) NOT NULL,            -- addition | deduction
    line_no     INT NOT NULL,
    description VARCHAR(200) NOT NULL,
    calc_type   VARCHAR(12) NOT NULL,            -- percentage | fixed
    percent     NUMERIC(7, 4) NOT NULL DEFAULT 0,
    amount      NUMERIC(20, 2) NOT NULL,         -- برای درصدی: محاسبه‌شده
    CONSTRAINT purchase_charges_kind CHECK (kind IN ('addition', 'deduction')),
    CONSTRAINT purchase_charges_calc CHECK (calc_type IN ('percentage', 'fixed')),
    CONSTRAINT purchase_charges_values CHECK (amount >= 0 AND percent >= 0 AND percent <= 100 AND btrim(description) <> '')
);
CREATE INDEX idx_purchase_charges_invoice ON purchase_invoice_charges (invoice_id);

-- رسیدهای انبار هر فاکتور (یکی برای هر انبار)
CREATE TABLE purchase_invoice_receipts (
    invoice_id     UUID NOT NULL REFERENCES purchase_invoices(id) ON DELETE CASCADE,
    warehouse_id   UUID NOT NULL REFERENCES warehouses(id),
    transaction_id UUID NOT NULL REFERENCES inventory_transactions(id),
    PRIMARY KEY (invoice_id, warehouse_id)
);

-- جست‌وجو روی شماره‌ی فاکتور فروشنده (trigram اگر افزونه هست)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm') THEN
        EXECUTE 'CREATE INDEX idx_purchase_invoices_supplier_trgm ON purchase_invoices USING gin (supplier_invoice_number gin_trgm_ops)';
    END IF;
END $$;

-- ── دسترسی‌ها (ماژول فروشگاه) ──
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:purchase:read',   'SAL', 'purchase', 'read',   'مشاهده فاکتورهای خرید'),
    (gen_random_uuid(), 'store:purchase:create', 'SAL', 'purchase', 'create', 'ثبت فاکتور خرید'),
    (gen_random_uuid(), 'store:purchase:update', 'SAL', 'purchase', 'update', 'ویرایش فاکتور خرید'),
    (gen_random_uuid(), 'store:purchase:delete', 'SAL', 'purchase', 'delete', 'حذف فاکتور خرید')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN permissions np ON np.code = 'store:purchase:' || op.action
 WHERE op.code LIKE 'purchases:invoice:%' OR op.code LIKE 'store:party:%'
ON CONFLICT DO NOTHING;
