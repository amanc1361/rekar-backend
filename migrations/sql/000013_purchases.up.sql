-- ════════════════════════════════════════════════════════════════════
-- Migration 000013: Purchases module
-- ساختار شبیه sales ولی برای خریدها:
-- — Suppliers (تامین‌کنندگان) به‌جای Customers
-- — Purchase Invoice (فاکتور خرید) به‌جای Sales Invoice
-- — Payments outgoing (پرداخت به تامین‌کننده) به‌جای Receipts
-- — Cost basis: قیمت خرید مستقیماً به موجودی انبار اعمال می‌شه
-- ════════════════════════════════════════════════════════════════════

-- ── Supplier (تامین‌کننده) ───────────────────────────────────────────
CREATE TABLE IF NOT EXISTS suppliers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code                TEXT NOT NULL,
    name                TEXT NOT NULL,
    supplier_type       TEXT NOT NULL DEFAULT 'person', -- person, company
    phone               TEXT,
    email               TEXT,
    address             TEXT,
    postal_code         TEXT,
    city                TEXT,
    national_id         TEXT,
    tax_id              TEXT,
    economic_code       TEXT,
    payment_terms_days  INT NOT NULL DEFAULT 0,
    payable_account_id  UUID REFERENCES ledger_accounts(id),
    floating_sub_id     UUID,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_suppliers_tenant ON suppliers(tenant_id);
CREATE INDEX idx_suppliers_name ON suppliers(tenant_id, name);
CREATE INDEX idx_suppliers_phone ON suppliers(phone) WHERE phone IS NOT NULL;

-- ── Purchase Document ───────────────────────────────────────────────
-- شامل: order (سفارش خرید)، invoice (فاکتور خرید)، return (برگشت از خرید)
CREATE TYPE purchase_doc_type AS ENUM (
    'order',         -- سفارش خرید
    'invoice',       -- فاکتور خرید
    'return'         -- برگشت از خرید
);

CREATE TYPE purchase_doc_status AS ENUM (
    'draft',
    'confirmed',
    'invoiced',
    'voided'
);

CREATE TABLE IF NOT EXISTS purchase_documents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id      UUID NOT NULL REFERENCES fiscal_years(id),
    document_type       purchase_doc_type NOT NULL,
    document_number     INT NOT NULL,
    status              purchase_doc_status NOT NULL DEFAULT 'draft',
    document_date       DATE NOT NULL,
    due_date            DATE,
    supplier_id         UUID NOT NULL REFERENCES suppliers(id),
    warehouse_id        UUID REFERENCES warehouses(id),
    reference           TEXT,
    description         TEXT,
    parent_document_id  UUID REFERENCES purchase_documents(id),
    subtotal            NUMERIC(20,2) NOT NULL DEFAULT 0,
    discount_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    overall_discount    NUMERIC(20,2) NOT NULL DEFAULT 0,
    overall_discount_pct NUMERIC(5,2) NOT NULL DEFAULT 0,
    tax_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_amount        NUMERIC(20,2) NOT NULL DEFAULT 0,
    paid_amount         NUMERIC(20,2) NOT NULL DEFAULT 0,
    journal_entry_id    UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    inventory_doc_id    UUID REFERENCES inventory_documents(id) ON DELETE SET NULL,
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    confirmed_at        TIMESTAMPTZ,
    confirmed_by        UUID,
    voided_at           TIMESTAMPTZ,
    voided_by           UUID,
    void_reason         TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, fiscal_year_id, document_type, document_number)
);
CREATE INDEX idx_purchase_docs_tenant ON purchase_documents(tenant_id);
CREATE INDEX idx_purchase_docs_fy ON purchase_documents(fiscal_year_id);
CREATE INDEX idx_purchase_docs_supplier ON purchase_documents(supplier_id);
CREATE INDEX idx_purchase_docs_status ON purchase_documents(status);

-- ── Purchase Document Lines ─────────────────────────────────────────
CREATE TABLE IF NOT EXISTS purchase_document_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id         UUID NOT NULL REFERENCES purchase_documents(id) ON DELETE CASCADE,
    line_no             INT NOT NULL,
    product_id          UUID NOT NULL REFERENCES products(id),
    description         TEXT,
    quantity            NUMERIC(20,4) NOT NULL,
    unit_price          NUMERIC(20,2) NOT NULL,
    discount_pct        NUMERIC(5,2) NOT NULL DEFAULT 0,
    discount_amount     NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_rate            NUMERIC(5,2) NOT NULL DEFAULT 0,
    tax_amount          NUMERIC(20,2) NOT NULL DEFAULT 0,
    line_total          NUMERIC(20,2) NOT NULL,
    UNIQUE (document_id, line_no)
);
CREATE INDEX idx_purchase_doc_lines_doc ON purchase_document_lines(document_id);
CREATE INDEX idx_purchase_doc_lines_product ON purchase_document_lines(product_id);

-- ── Purchase Payments (پرداخت به تامین‌کننده) ───────────────────────
CREATE TYPE purchase_payment_method AS ENUM (
    'cash', 'bank_transfer', 'card', 'cheque', 'other'
);

CREATE TABLE IF NOT EXISTS purchase_payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id      UUID NOT NULL REFERENCES fiscal_years(id),
    payment_number      INT NOT NULL,
    payment_date        DATE NOT NULL,
    supplier_id         UUID NOT NULL REFERENCES suppliers(id),
    purchase_document_id UUID REFERENCES purchase_documents(id),
    method              purchase_payment_method NOT NULL DEFAULT 'cash',
    amount              NUMERIC(20,2) NOT NULL,
    reference           TEXT,
    description         TEXT,
    cash_account_id     UUID REFERENCES ledger_accounts(id),
    journal_entry_id    UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    is_voided           BOOLEAN NOT NULL DEFAULT FALSE,
    voided_at           TIMESTAMPTZ,
    voided_by           UUID,
    void_reason         TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID NOT NULL,
    UNIQUE (tenant_id, fiscal_year_id, payment_number)
);
CREATE INDEX idx_purchase_payments_tenant ON purchase_payments(tenant_id);
CREATE INDEX idx_purchase_payments_supplier ON purchase_payments(supplier_id);
CREATE INDEX idx_purchase_payments_doc ON purchase_payments(purchase_document_id);

-- ── Purchase Payment Allocations (تقسیم یک پرداخت بین چند فاکتور) ──
CREATE TABLE IF NOT EXISTS purchase_payment_allocations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id          UUID NOT NULL REFERENCES purchase_payments(id) ON DELETE CASCADE,
    purchase_document_id UUID NOT NULL REFERENCES purchase_documents(id),
    amount              NUMERIC(20,2) NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (payment_id, purchase_document_id)
);
CREATE INDEX idx_purchase_pay_alloc_payment ON purchase_payment_allocations(payment_id);
CREATE INDEX idx_purchase_pay_alloc_doc ON purchase_payment_allocations(purchase_document_id);

-- ── Purchases Settings ──────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS purchases_settings (
    tenant_id           UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    default_payable_account_id  UUID REFERENCES ledger_accounts(id),
    default_cash_account_id     UUID REFERENCES ledger_accounts(id),
    default_purchase_account_id UUID REFERENCES ledger_accounts(id),
    default_tax_account_id      UUID REFERENCES ledger_accounts(id),
    default_warehouse_id        UUID REFERENCES warehouses(id),
    default_supplier_floating_sub_id UUID,
    default_tax_rate            NUMERIC(5,2) NOT NULL DEFAULT 9,
    require_supplier_code       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Permissions ─────────────────────────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('PURCHASES', 'خرید', 'تامین‌کنندگان، اسناد خرید و پرداخت‌ها', 7, TRUE)
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('purchases:supplier:read',   'PURCHASES', 'supplier', 'read',   'مشاهده تامین‌کنندگان'),
  ('purchases:supplier:create', 'PURCHASES', 'supplier', 'create', 'افزودن تامین‌کننده'),
  ('purchases:supplier:update', 'PURCHASES', 'supplier', 'update', 'ویرایش تامین‌کننده'),
  ('purchases:supplier:delete', 'PURCHASES', 'supplier', 'delete', 'حذف تامین‌کننده'),
  ('purchases:invoice:read',    'PURCHASES', 'invoice',  'read',   'مشاهده اسناد خرید'),
  ('purchases:invoice:create',  'PURCHASES', 'invoice',  'create', 'ایجاد سند خرید'),
  ('purchases:invoice:update',  'PURCHASES', 'invoice',  'update', 'ویرایش سند خرید'),
  ('purchases:invoice:delete',  'PURCHASES', 'invoice',  'delete', 'حذف سند خرید'),
  ('purchases:invoice:confirm', 'PURCHASES', 'invoice',  'confirm','تأیید سند خرید'),
  ('purchases:invoice:void',    'PURCHASES', 'invoice',  'void',   'ابطال سند خرید'),
  ('purchases:payment:read',    'PURCHASES', 'payment',  'read',   'مشاهده پرداخت‌ها'),
  ('purchases:payment:create',  'PURCHASES', 'payment',  'create', 'ثبت پرداخت'),
  ('purchases:payment:void',    'PURCHASES', 'payment',  'void',   'ابطال پرداخت'),
  ('purchases:settings:read',   'PURCHASES', 'settings', 'read',   'مشاهده تنظیمات خرید'),
  ('purchases:settings:update', 'PURCHASES', 'settings', 'update', 'ویرایش تنظیمات خرید'),
  ('purchases:report:read',     'PURCHASES', 'report',   'read',   'مشاهده گزارش‌های خرید')
ON CONFLICT (code) DO NOTHING;

-- ── اعطای همه‌ی purchases permissions به نقش admin ──────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.module_code = 'PURCHASES'
ON CONFLICT DO NOTHING;

-- ── viewer: فقط read ────────────────────────────────────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'viewer'
  AND p.module_code = 'PURCHASES' AND p.action = 'read'
ON CONFLICT DO NOTHING;
