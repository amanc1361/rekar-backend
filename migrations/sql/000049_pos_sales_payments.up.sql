-- ════════════════════════════════════════════════════════════════════
-- Migration 000049: POS Sales & Payments (Phase B.1)
-- ════════════════════════════════════════════════════════════════════
-- این migration:
--   ۱. pos_sales — هر فروش POS که به sales_documents لینک است
--   ۲. pos_sale_items — اقلام (metadata POS فراتر از sales_document_items)
--   ۳. pos_payments — پرداخت‌های mixed (نقد + کارت + چک + ...)
--   ۴. store_credits — اعتبار فروشگاه مشتری
--   ۵. update pos_sessions.totals با trigger
--
-- اصل معماری:
--   pos_sale ← sales_document (یک‌به‌یک — POS فقط wrapper اضافی)
--   payments تجمیعی per sale
-- ════════════════════════════════════════════════════════════════════

-- ── enum برای روش پرداخت ─────────────────────────────────────────
DO $$ BEGIN
  CREATE TYPE pos_payment_method AS ENUM (
    'cash',           -- نقد
    'card',           -- کارت بانکی
    'cheque',         -- چک
    'coupon',         -- کوپن تخفیف (کاهش از کل)
    'loyalty_points', -- امتیاز وفاداری
    'store_credit',   -- اعتبار فروشگاه
    'on_account',     -- نسیه (به حساب مشتری)
    'change'          -- پسماند برای مشتری (negative)
  );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
  CREATE TYPE pos_sale_status AS ENUM (
    'completed',  -- نهایی شده — sale + journal + inventory done
    'voided',     -- باطل شده
    'returned'    -- مرجوع شده (تمام یا جزئی)
  );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

-- ── pos_sales ────────────────────────────────────────────────────
-- یک wrapper روی sales_documents با اطلاعات اضافی مخصوص POS
CREATE TABLE IF NOT EXISTS pos_sales (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- لینک به sales_document — این "حقیقت" است
    sales_document_id  UUID         NOT NULL REFERENCES sales_documents(id) ON DELETE RESTRICT,

    -- لینک به session (هر فروش متعلق به یک شیفت)
    session_id         UUID         NOT NULL REFERENCES pos_sessions(id) ON DELETE RESTRICT,
    register_id        UUID         NOT NULL REFERENCES pos_registers(id) ON DELETE RESTRICT,
    cashier_id         UUID         NOT NULL REFERENCES pos_cashiers(id) ON DELETE RESTRICT,

    -- وضعیت POS-specific
    status             pos_sale_status NOT NULL DEFAULT 'completed',

    -- خلاصه برای گزارش سریع (denormalized — همگام با sales_document)
    sale_number        VARCHAR(20)  NOT NULL,    -- شماره فاکتور POS (متفاوت از document_number کلی)
    total_amount       NUMERIC(20,2) NOT NULL,   -- مبلغ نهایی (پس از تخفیف و مالیات)
    paid_amount        NUMERIC(20,2) NOT NULL DEFAULT 0,
    change_amount      NUMERIC(20,2) NOT NULL DEFAULT 0,  -- پسماند برای مشتری (مثبت)

    -- اطلاعات اضافی
    customer_name      VARCHAR(200), -- snapshot نام مشتری (اگر متفرقه باشد NULL)
    notes              TEXT,
    receipt_printed    BOOLEAN      NOT NULL DEFAULT FALSE,
    receipt_print_count INT         NOT NULL DEFAULT 0,

    -- ارجاع به فاکتور برگشتی (اگر این فاکتور برگشت داشته)
    returned_document_id UUID       REFERENCES sales_documents(id),

    -- audit
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    voided_at          TIMESTAMPTZ,
    voided_by          UUID         REFERENCES users(id) ON DELETE SET NULL,
    void_reason        TEXT,

    -- محدودیت: هر sales_document فقط یک pos_sale می‌تواند داشته باشد
    CONSTRAINT uq_pos_sale_doc UNIQUE (sales_document_id),
    -- شماره فاکتور POS در هر tenant یکتا
    CONSTRAINT uq_pos_sale_number UNIQUE (tenant_id, sale_number)
);

CREATE INDEX IF NOT EXISTS idx_pos_sales_session_status
    ON pos_sales(session_id, status);

CREATE INDEX IF NOT EXISTS idx_pos_sales_tenant_created
    ON pos_sales(tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_pos_sales_cashier
    ON pos_sales(cashier_id, created_at DESC);

COMMENT ON TABLE pos_sales IS
    'فروش‌های POS — wrapper روی sales_documents با اطلاعات شیفت و POS';
COMMENT ON COLUMN pos_sales.change_amount IS
    'پسماند نقد برای مشتری — وقتی مشتری بیش از مبلغ پرداخت می‌کند';

-- ── pos_payments ─────────────────────────────────────────────────
-- هر فروش می‌تواند چند پرداخت داشته باشد (mixed payment)
CREATE TABLE IF NOT EXISTS pos_payments (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    pos_sale_id        UUID         NOT NULL REFERENCES pos_sales(id) ON DELETE CASCADE,

    -- ترتیب نمایش در رسید
    sort_order         INT          NOT NULL DEFAULT 0,

    -- نوع و مبلغ
    method             pos_payment_method NOT NULL,
    amount             NUMERIC(20,2) NOT NULL CHECK (amount >= 0),

    -- جزئیات اختصاصی هر method (JSON برای انعطاف)
    -- نمونه:
    --   card:    { "terminal_id": "...", "reference": "...", "card_last4": "..." }
    --   cheque:  { "cheque_number": "...", "bank": "...", "due_date": "...", "branch": "..." }
    --   coupon:  { "code": "SUMMER25", "discount_pct": 10 }
    --   loyalty: { "points_used": 5000 }
    details            JSONB,

    -- لینک به objects مرتبط در DB (اگر هست)
    cheque_id          UUID,         -- در آینده FK به treasury.cheques
    bank_account_id    UUID,         -- در آینده FK به bank_accounts (برای کارت)
    coupon_id          UUID,         -- در آینده FK به coupons

    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pos_payments_sale
    ON pos_payments(pos_sale_id, sort_order);

CREATE INDEX IF NOT EXISTS idx_pos_payments_method
    ON pos_payments(tenant_id, method, created_at DESC);

COMMENT ON TABLE pos_payments IS
    'پرداخت‌های فاکتور POS — هر فاکتور می‌تواند چند پرداخت با روش‌های متفاوت داشته باشد';

-- ── store_credits ────────────────────────────────────────────────
-- اعتبار فروشگاه برای مشتری (مثل گیفت‌کارت یا برگشت)
CREATE TABLE IF NOT EXISTS store_credits (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    customer_id        UUID         NOT NULL REFERENCES customers(id) ON DELETE CASCADE,

    -- مانده فعلی
    balance            NUMERIC(20,2) NOT NULL DEFAULT 0,

    -- اطلاعات
    notes              TEXT,
    expires_at         DATE,            -- اختیاری

    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- هر مشتری یک رکورد store_credit دارد
    CONSTRAINT uq_store_credit_customer UNIQUE (tenant_id, customer_id),
    CONSTRAINT chk_balance_nonneg CHECK (balance >= 0)
);

CREATE INDEX IF NOT EXISTS idx_store_credits_tenant
    ON store_credits(tenant_id)
    WHERE balance > 0;

-- تراکنش‌های اعتبار فروشگاه (تاریخچه‌ی شارژ و مصرف)
CREATE TABLE IF NOT EXISTS store_credit_movements (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    store_credit_id    UUID         NOT NULL REFERENCES store_credits(id) ON DELETE CASCADE,

    -- نوع
    -- credit: شارژ (مثبت)
    -- debit:  مصرف (منفی)
    direction          VARCHAR(10)  NOT NULL CHECK (direction IN ('credit','debit')),
    amount             NUMERIC(20,2) NOT NULL CHECK (amount > 0),

    -- مرجع
    source             VARCHAR(50)  NOT NULL,  -- 'return', 'gift_card', 'manual', 'pos_sale'
    reference_id       UUID,                    -- pos_sale_id یا ...
    notes              TEXT,

    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         UUID         REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_store_credit_movements_credit
    ON store_credit_movements(store_credit_id, created_at DESC);

COMMENT ON TABLE store_credits IS
    'اعتبار فروشگاه — مانده‌ی هر مشتری برای گیفت کارت یا بازگشت';

-- ── permissions ──────────────────────────────────────────────────
-- یک module برای storefront/POS فروشگاهی
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('STOREFRONT', 'فروشگاه و POS', 'فروش حضوری، POS، اعتبار فروشگاه', 95, TRUE)
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('store:cashier:read',    'STOREFRONT', 'cashier',      'read',     'مشاهده صندوقداران'),
  ('store:cashier:manage',  'STOREFRONT', 'cashier',      'manage',   'مدیریت صندوقداران'),
  ('store:session:read',    'STOREFRONT', 'session',      'read',     'مشاهده شیفت‌ها'),
  ('store:session:close',   'STOREFRONT', 'session',      'close',    'بستن شیفت'),
  ('store:sale:create',     'STOREFRONT', 'sale',         'create',   'صدور فروش POS'),
  ('store:sale:void',       'STOREFRONT', 'sale',         'void',     'باطل کردن فروش POS'),
  ('store:sale:read',       'STOREFRONT', 'sale',         'read',     'مشاهده فروش‌های POS'),
  ('store:credit:manage',   'STOREFRONT', 'store_credit', 'manage',   'مدیریت اعتبار فروشگاه')
ON CONFLICT (code) DO NOTHING;

-- اعطای همه permissions به نقش admin سیستم
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'store:cashier:read', 'store:cashier:manage',
    'store:session:read', 'store:session:close',
    'store:sale:create', 'store:sale:void', 'store:sale:read',
    'store:credit:manage'
  )
ON CONFLICT DO NOTHING;
