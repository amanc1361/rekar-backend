-- 000130_store_returns
--
-- برگشت از خرید و برگشت از فروش (فروشگاه) — فقط از فاکتور اصلی و فقط کالا.
-- برگشت مالک سند حسابداری است؛ سند انبار (انواع موجود «برگشت از خرید» / «برگشت از فروش»، بدون
-- سند حسابداری خود) فقط اثر موجودی دارد. بها از حرکت سند اصلی (مرجع بها در Inventory).

-- ── Inventory: مرجع بهای ردیف (بهای حرکت ردیف سند اصلی، نه بهای ورودی/میانگین روز) ──
ALTER TABLE inventory_transaction_lines ADD COLUMN cost_source_line_id UUID REFERENCES inventory_transaction_lines(id);

-- ── Accounting: اسناد برگشت در گروه فروشگاه ──
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('STORE_PRET_PAYABLE',    'amount', 'مبلغ نهایی برگشت از خرید', 'کاهش بدهی به طرف حساب', TRUE),
    ('STORE_PRET_COST',       'amount', 'بهای کالای برگشتی به فروشنده', 'بهای خروج — محاسبه‌شده توسط Inventory', TRUE),
    ('STORE_PRET_VAT',        'amount', 'ارزش افزوده‌ی برگشت از خرید', 'برگشت اعتبار مالیات خرید', TRUE),
    ('STORE_PRET_GAIN',       'amount', 'مازاد مبلغ برگشت بر بها', 'مبلغ تجاری برگشت بیشتر از بهای موجودی', TRUE),
    ('STORE_PRET_LOSS',       'amount', 'کسری مبلغ برگشت از بها', 'مبلغ تجاری برگشت کمتر از بهای موجودی', TRUE),
    ('STORE_SRET_GOODS',      'amount', 'برگشت از فروش کالا', 'خالص ردیف‌ها + سهم اضافات منهای سهم کسورات', TRUE),
    ('STORE_SRET_VAT',        'amount', 'ارزش افزوده‌ی برگشت از فروش', 'برگشت مالیات فروش', TRUE),
    ('STORE_SRET_RECEIVABLE', 'amount', 'مبلغ نهایی برگشت از فروش', 'کاهش طلب از طرف حساب', TRUE),
    ('STORE_SRET_COST',       'amount', 'بهای کالای برگشتی از مشتری', 'بهای حواله‌ی فروش اصلی — بازگردانده توسط Inventory', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT x.code, x.title, 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active', g.id
  FROM posting_document_groups g, (VALUES ('STORE_PURCHASE_RETURN', 'برگشت از خرید'), ('STORE_SALE_RETURN', 'برگشت از فروش')) AS x(code, title)
 WHERE g.code = 'STORE';

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, f.key = 'STORE_PARTY_TAFS', x.seq
  FROM posting_document_types d JOIN (VALUES
       ('STORE_PURCHASE_RETURN', 'STORE_PARTY_TAFS', 1), ('STORE_PURCHASE_RETURN', 'STORE_PRET_PAYABLE', 2), ('STORE_PURCHASE_RETURN', 'STORE_PRET_COST', 3),
       ('STORE_PURCHASE_RETURN', 'STORE_PRET_VAT', 4), ('STORE_PURCHASE_RETURN', 'STORE_PRET_GAIN', 5), ('STORE_PURCHASE_RETURN', 'STORE_PRET_LOSS', 6),
       ('STORE_SALE_RETURN', 'STORE_PARTY_TAFS', 1), ('STORE_SALE_RETURN', 'STORE_SRET_GOODS', 2), ('STORE_SALE_RETURN', 'STORE_SRET_VAT', 3),
       ('STORE_SALE_RETURN', 'STORE_SRET_RECEIVABLE', 4), ('STORE_SALE_RETURN', 'STORE_SRET_COST', 5)) AS x(doc, key, seq) ON x.doc = d.code
  JOIN posting_field_definitions f ON f.key = x.key;

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, a.id, x.side, x.moen, x.src, CASE WHEN x.src = 'from_request' THEN t.id END, TRUE
  FROM posting_document_types d
  JOIN posting_field_definitions t ON t.key = 'STORE_PARTY_TAFS'
  JOIN (VALUES
       ('STORE_PURCHASE_RETURN', 1, 'کاهش بدهی به طرف حساب بابت برگشت', 'STORE_PRET_PAYABLE', 'debit',  '30101', 'from_request'),
       ('STORE_PURCHASE_RETURN', 2, 'خروج موجودی کالای برگشتی',         'STORE_PRET_COST',    'credit', '10501', 'none'),
       ('STORE_PURCHASE_RETURN', 3, 'برگشت ارزش افزوده‌ی خرید',          'STORE_PRET_VAT',     'credit', '10603', 'none'),
       ('STORE_PURCHASE_RETURN', 4, 'مازاد مبلغ برگشت بر بها',           'STORE_PRET_GAIN',    'credit', '60201', 'none'),
       ('STORE_PURCHASE_RETURN', 5, 'کسری مبلغ برگشت از بها',            'STORE_PRET_LOSS',    'debit',  '70601', 'none'),
       ('STORE_SALE_RETURN',     1, 'برگشت از فروش کالا',                'STORE_SRET_GOODS',   'debit',  '60104', 'none'),
       ('STORE_SALE_RETURN',     2, 'برگشت ارزش افزوده‌ی فروش',          'STORE_SRET_VAT',     'debit',  '30302', 'none'),
       ('STORE_SALE_RETURN',     3, 'کاهش طلب از طرف حساب بابت برگشت', 'STORE_SRET_RECEIVABLE', 'credit', '10301', 'from_request'),
       ('STORE_SALE_RETURN',     4, 'ورود موجودی کالای برگشتی',          'STORE_SRET_COST',    'debit',  '10501', 'none'),
       ('STORE_SALE_RETURN',     5, 'برگشت بهای تمام‌شده',               'STORE_SRET_COST',    'credit', '70101', 'none'))
       AS x(doc, seq, title, amount_key, side, moen, src) ON x.doc = d.code
  JOIN posting_field_definitions a ON a.key = x.amount_key;

-- ── Store: برگشت‌ها (هم‌ساختار برای خرید و فروش) ──
DO $$
DECLARE k TEXT;
BEGIN
  FOREACH k IN ARRAY ARRAY['purchase', 'sale'] LOOP
    EXECUTE format($f$
      CREATE TABLE %1$s_returns (
        id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        tenant_id               UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
        fiscal_year_id          UUID NOT NULL REFERENCES fiscal_years(id),
        return_number           BIGINT NOT NULL,
        return_date             DATE NOT NULL,
        original_invoice_id     UUID NOT NULL REFERENCES %1$s_invoices(id),
        party_id                UUID NOT NULL REFERENCES parties(id),
        vat_enabled             BOOLEAN NOT NULL DEFAULT FALSE,
        send_to_taxpayer_system BOOLEAN NOT NULL DEFAULT FALSE,
        description             TEXT,
        gross_total             NUMERIC(20, 2) NOT NULL DEFAULT 0,
        line_discount_total     NUMERIC(20, 2) NOT NULL DEFAULT 0,
        lines_net_total         NUMERIC(20, 2) NOT NULL DEFAULT 0,
        additions_total         NUMERIC(20, 2) NOT NULL DEFAULT 0,
        deductions_total        NUMERIC(20, 2) NOT NULL DEFAULT 0,
        vat_total               NUMERIC(20, 2) NOT NULL DEFAULT 0,
        final_amount            NUMERIC(20, 2) NOT NULL DEFAULT 0,
        cost_total              NUMERIC(20, 4) NOT NULL DEFAULT 0,
        line_count              INT NOT NULL DEFAULT 0,
        attachment_key          TEXT,
        attachment_name         VARCHAR(255),
        attachment_type         VARCHAR(100),
        attachment_size         INT,
        voucher_id              UUID,
        client_request_id       UUID,
        created_by              UUID,
        updated_by              UUID,
        created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
        updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
        CONSTRAINT %1$s_returns_number_unique UNIQUE (tenant_id, return_number),
        CONSTRAINT %1$s_returns_request_unique UNIQUE (tenant_id, client_request_id),
        CONSTRAINT %1$s_returns_final_non_negative CHECK (final_amount >= 0))$f$, k);
    EXECUTE format('CREATE INDEX idx_%1$s_returns_tenant_date ON %1$s_returns (tenant_id, return_date DESC)', k);
    EXECUTE format('CREATE INDEX idx_%1$s_returns_original ON %1$s_returns (original_invoice_id)', k);
    EXECUTE format($f$
      CREATE TABLE %1$s_return_lines (
        id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        return_id           UUID NOT NULL REFERENCES %1$s_returns(id) ON DELETE CASCADE,
        line_no             INT NOT NULL,
        original_line_id    UUID NOT NULL REFERENCES %1$s_invoice_lines(id),  -- محدودکننده: فاکتور دارای برگشت ویرایش/حذف نمی‌شود
        variant_id          UUID NOT NULL REFERENCES product_variants(id),
        warehouse_id        UUID NOT NULL REFERENCES warehouses(id),
        unit_id             UUID NOT NULL REFERENCES units(id),
        item_code           VARCHAR(60) NOT NULL,
        item_name           VARCHAR(300) NOT NULL,
        unit_name           VARCHAR(50) NOT NULL,
        quantity            NUMERIC(20, 4) NOT NULL CHECK (quantity > 0),
        original_unit_price NUMERIC(20, 2) NOT NULL,
        unit_price          NUMERIC(20, 2) NOT NULL CHECK (unit_price >= 0),
        discount_percent    NUMERIC(7, 4) NOT NULL DEFAULT 0,
        discount_amount     NUMERIC(20, 2) NOT NULL DEFAULT 0,
        gross_amount        NUMERIC(20, 2) NOT NULL,
        net_amount          NUMERIC(20, 2) NOT NULL,
        allocated_charges   NUMERIC(20, 2) NOT NULL DEFAULT 0,
        vat_rate            NUMERIC(7, 4) NOT NULL DEFAULT 0,
        vat_amount          NUMERIC(20, 2) NOT NULL DEFAULT 0,
        description         VARCHAR(300),
        CONSTRAINT %1$s_return_lines_discount CHECK (discount_amount >= 0 AND discount_amount <= gross_amount AND discount_percent BETWEEN 0 AND 100),
        CONSTRAINT %1$s_return_lines_unique_no UNIQUE (return_id, line_no))$f$, k);
    EXECUTE format('CREATE INDEX idx_%1$s_return_lines_original ON %1$s_return_lines (original_line_id)', k);
    EXECUTE format($f$
      CREATE TABLE %1$s_return_charges (
        id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        invoice_id  UUID NOT NULL REFERENCES %1$s_returns(id) ON DELETE CASCADE,
        kind        VARCHAR(10) NOT NULL CHECK (kind IN ('addition', 'deduction')),
        line_no     INT NOT NULL,
        description VARCHAR(200) NOT NULL DEFAULT '',
        calc_type   VARCHAR(12) NOT NULL CHECK (calc_type IN ('percentage', 'fixed')),
        percent     NUMERIC(7, 4) NOT NULL DEFAULT 0,
        amount      NUMERIC(20, 2) NOT NULL,
        CHECK (amount >= 0 AND percent >= 0 AND percent <= 100))$f$, k);
    -- اسناد انبار هر برگشت (یکی برای هر انبار) و بهای Inventory؛ invoice_id = شناسه‌ی برگشت (قرارداد همگام‌سازی انبار)
    EXECUTE format($f$
      CREATE TABLE %1$s_return_stock (
        invoice_id     UUID NOT NULL REFERENCES %1$s_returns(id) ON DELETE CASCADE,
        warehouse_id   UUID NOT NULL REFERENCES warehouses(id),
        transaction_id UUID NOT NULL REFERENCES inventory_transactions(id),
        cost           NUMERIC(20, 4) NOT NULL DEFAULT 0,
        PRIMARY KEY (invoice_id, warehouse_id))$f$, k);
  END LOOP;
END $$;
