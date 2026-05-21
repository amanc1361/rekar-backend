-- ════════════════════════════════════════════════════════════════════
-- Migration 000015: Treasury Module (خزانه‌داری)
-- — Cash Boxes (صندوق‌ها)
-- — Bank Accounts (حساب‌های بانکی)
-- — Cheques (چک‌های دریافتی و صادره)
-- — Treasury Transactions (تراکنش‌ها)
-- — Internal Transfers (انتقال بین حساب‌ها)
-- — Bank Reconciliation (تطبیق بانکی)
-- ════════════════════════════════════════════════════════════════════

INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('TREASURY', 'خزانه‌داری', 'صندوق، بانک، چک، انتقال و تطبیق بانکی', 8, TRUE)
ON CONFLICT (code) DO NOTHING;

-- ── Cash Boxes ────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS cash_boxes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code            TEXT NOT NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    currency_code   VARCHAR(3) NOT NULL DEFAULT 'IRR',
    ledger_account_id UUID REFERENCES ledger_accounts(id),
    custodian_name  TEXT,
    location        TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    is_default      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_cash_boxes_tenant ON cash_boxes(tenant_id);

-- ── Bank Accounts ─────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS bank_accounts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code            TEXT NOT NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    bank_name       TEXT NOT NULL,
    branch_name     TEXT,
    branch_code     TEXT,
    account_number  TEXT NOT NULL,
    iban            TEXT,
    card_number     TEXT,
    swift_code      TEXT,
    account_type    TEXT NOT NULL DEFAULT 'current', -- current, savings, loan, other
    currency_code   VARCHAR(3) NOT NULL DEFAULT 'IRR',
    ledger_account_id UUID REFERENCES ledger_accounts(id),
    holder_name     TEXT,
    opening_balance NUMERIC(20,2) NOT NULL DEFAULT 0,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    is_default      BOOLEAN NOT NULL DEFAULT FALSE,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_bank_accounts_tenant ON bank_accounts(tenant_id);

-- ── Cheque Books ──────────────────────────────────────────────────
-- دسته چک — یک سری چک با شماره سریال متوالی
CREATE TABLE IF NOT EXISTS cheque_books (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bank_account_id UUID NOT NULL REFERENCES bank_accounts(id),
    series_number   TEXT NOT NULL, -- شماره سری دسته‌چک
    start_number    INT NOT NULL,  -- شماره چک ابتدای دسته
    end_number      INT NOT NULL,  -- شماره چک انتهای دسته
    received_date   DATE NOT NULL DEFAULT CURRENT_DATE,
    notes           TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, bank_account_id, series_number)
);
CREATE INDEX idx_cheque_books_tenant ON cheque_books(tenant_id);
CREATE INDEX idx_cheque_books_bank ON cheque_books(bank_account_id);

-- ── Cheques ───────────────────────────────────────────────────────
-- چک‌های دریافتی (received): از مشتری/شخص ثالث دریافت می‌شه
-- چک‌های صادره (issued): توسط شرکت صادر می‌شه

CREATE TYPE cheque_direction AS ENUM ('received', 'issued');

-- چرخه وضعیت چک:
--   received (دریافتی):
--     in_hand          → چک در دست شرکت
--     deposited        → به بانک سپرده شده (در انتظار وصول)
--     cleared          → وصول شده
--     bounced          → برگشت خورده
--     returned_to_payer → به طرف برگردانده شده
--   issued (صادره):
--     drafted          → آماده صدور (در دسته چک)
--     issued           → صادر و تحویل شده (در انتظار وصول از حساب ما)
--     paid             → از حساب ما پرداخت شد
--     bounced          → برگشت زده شد (عدم موجودی)
--     cancelled        → باطل شد (در صورت داشتن چک کاغذی پاره می‌شه)
CREATE TYPE cheque_status AS ENUM (
    'in_hand', 'deposited', 'cleared', 'bounced', 'returned_to_payer',
    'drafted', 'issued', 'paid', 'cancelled'
);

CREATE TABLE IF NOT EXISTS cheques (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    direction       cheque_direction NOT NULL,
    status          cheque_status NOT NULL,

    -- شماره چک
    cheque_number   TEXT NOT NULL,
    serial_number   TEXT, -- شماره سری

    -- بانک
    bank_account_id UUID REFERENCES bank_accounts(id), -- برای صادره الزامی، برای دریافتی اختیاری
    cheque_book_id  UUID REFERENCES cheque_books(id),  -- برای صادره
    bank_name       TEXT, -- نام بانک چک (برای دریافتی)
    branch_name     TEXT,

    -- تاریخ‌ها
    issue_date      DATE NOT NULL,    -- تاریخ صدور
    due_date        DATE NOT NULL,    -- تاریخ سررسید
    cleared_date    DATE,             -- تاریخ وصول/پرداخت واقعی

    -- مبلغ
    amount          NUMERIC(20,2) NOT NULL,
    currency_code   VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- طرفین
    -- برای دریافتی: payer = صادرکننده (مشتری/طرف)، payee = ما
    -- برای صادره:   payer = ما، payee = گیرنده (تامین‌کننده/طرف)
    payer_name      TEXT NOT NULL,    -- صاحب چک (صادرکننده)
    payer_id_no     TEXT,             -- کد ملی/شناسه ملی صادرکننده
    payee_name      TEXT,             -- در وجه

    -- اتصال به مدل‌های دیگه
    customer_id     UUID,             -- اگر از مشتری دریافت شده
    supplier_id     UUID,             -- اگر به تامین‌کننده داده شده
    sales_payment_id    UUID,         -- ارتباط با دریافت فروش
    purchase_payment_id UUID,         -- ارتباط با پرداخت خرید

    -- accounting linkage
    journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    bounce_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- وضعیت تغییر
    deposited_to_account_id UUID REFERENCES bank_accounts(id), -- چک دریافتی به این حساب سپرده شد
    deposited_at    TIMESTAMPTZ,
    cleared_at      TIMESTAMPTZ,
    bounced_at      TIMESTAMPTZ,
    bounce_reason   TEXT,

    -- متادیتا
    description     TEXT,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_cheques_tenant ON cheques(tenant_id);
CREATE INDEX idx_cheques_direction_status ON cheques(direction, status);
CREATE INDEX idx_cheques_due_date ON cheques(due_date);
CREATE INDEX idx_cheques_bank ON cheques(bank_account_id);
CREATE INDEX idx_cheques_customer ON cheques(customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX idx_cheques_supplier ON cheques(supplier_id) WHERE supplier_id IS NOT NULL;

-- ── Treasury Transactions ──────────────────────────────────────────
-- تراکنش‌های صندوق و بانک — هر تراکنش یک ورود/خروج وجه است
CREATE TYPE treasury_account_type AS ENUM ('cash_box', 'bank_account');
CREATE TYPE treasury_direction AS ENUM ('in', 'out'); -- ورودی یا خروجی
CREATE TYPE treasury_method AS ENUM (
    'cash', 'transfer', 'card', 'pos', 'online', 'cheque', 'other'
);

CREATE TABLE IF NOT EXISTS treasury_transactions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id     UUID NOT NULL REFERENCES fiscal_years(id),
    transaction_number INT NOT NULL,
    transaction_date   DATE NOT NULL,
    direction          treasury_direction NOT NULL,
    method             treasury_method NOT NULL DEFAULT 'cash',

    -- حساب: یا صندوق یا بانک (یکی از این دو الزامی)
    account_type       treasury_account_type NOT NULL,
    cash_box_id        UUID REFERENCES cash_boxes(id),
    bank_account_id    UUID REFERENCES bank_accounts(id),

    amount             NUMERIC(20,2) NOT NULL,
    currency_code      VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- اتصال‌ها
    counterparty_account_id UUID REFERENCES ledger_accounts(id), -- حساب طرف مقابل (مثلاً هزینه)
    reference          TEXT,        -- شماره مرجع (شماره پیگیری بانک، شماره چک، ...)
    description        TEXT,

    cheque_id          UUID REFERENCES cheques(id),
    sales_payment_id   UUID,        -- ارتباط با دریافت فروش
    purchase_payment_id UUID,       -- ارتباط با پرداخت خرید
    transfer_id        UUID,        -- ارتباط با internal_transfer

    journal_entry_id   UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    is_reconciled      BOOLEAN NOT NULL DEFAULT FALSE,
    reconciled_at      TIMESTAMPTZ,
    bank_statement_ref TEXT,

    is_voided          BOOLEAN NOT NULL DEFAULT FALSE,
    voided_at          TIMESTAMPTZ,
    voided_by          UUID,
    void_reason        TEXT,

    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID NOT NULL,
    UNIQUE (tenant_id, fiscal_year_id, transaction_number)
);
CREATE INDEX idx_treasury_tx_tenant ON treasury_transactions(tenant_id);
CREATE INDEX idx_treasury_tx_date ON treasury_transactions(transaction_date);
CREATE INDEX idx_treasury_tx_cashbox ON treasury_transactions(cash_box_id) WHERE cash_box_id IS NOT NULL;
CREATE INDEX idx_treasury_tx_bank ON treasury_transactions(bank_account_id) WHERE bank_account_id IS NOT NULL;
CREATE INDEX idx_treasury_tx_reconciled ON treasury_transactions(is_reconciled);

-- ── Internal Transfers ─────────────────────────────────────────────
-- انتقال بین صندوق/بانک‌ها
CREATE TABLE IF NOT EXISTS internal_transfers (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id     UUID NOT NULL REFERENCES fiscal_years(id),
    transfer_number    INT NOT NULL,
    transfer_date      DATE NOT NULL,

    from_type          treasury_account_type NOT NULL,
    from_cash_box_id   UUID REFERENCES cash_boxes(id),
    from_bank_id       UUID REFERENCES bank_accounts(id),

    to_type            treasury_account_type NOT NULL,
    to_cash_box_id     UUID REFERENCES cash_boxes(id),
    to_bank_id         UUID REFERENCES bank_accounts(id),

    amount             NUMERIC(20,2) NOT NULL,
    fee                NUMERIC(20,2) NOT NULL DEFAULT 0,  -- کارمزد بانکی
    fee_account_id     UUID REFERENCES ledger_accounts(id),

    method             treasury_method NOT NULL DEFAULT 'transfer',
    reference          TEXT,
    description        TEXT,

    out_transaction_id UUID REFERENCES treasury_transactions(id),
    in_transaction_id  UUID REFERENCES treasury_transactions(id),

    journal_entry_id   UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    is_voided          BOOLEAN NOT NULL DEFAULT FALSE,
    voided_at          TIMESTAMPTZ,
    voided_by          UUID,
    void_reason        TEXT,

    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID NOT NULL,
    UNIQUE (tenant_id, fiscal_year_id, transfer_number)
);
CREATE INDEX idx_internal_tx_tenant ON internal_transfers(tenant_id);

-- ── Bank Statements (صورت‌حساب بانک) ───────────────────────────────
-- برای تطبیق با تراکنش‌های ثبت‌شده در سیستم
CREATE TABLE IF NOT EXISTS bank_statements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bank_account_id UUID NOT NULL REFERENCES bank_accounts(id),
    statement_date  DATE NOT NULL,
    period_start    DATE NOT NULL,
    period_end      DATE NOT NULL,
    opening_balance NUMERIC(20,2) NOT NULL DEFAULT 0,
    closing_balance NUMERIC(20,2) NOT NULL,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID NOT NULL
);
CREATE INDEX idx_bank_stmt_tenant ON bank_statements(tenant_id);
CREATE INDEX idx_bank_stmt_bank ON bank_statements(bank_account_id);

CREATE TABLE IF NOT EXISTS bank_statement_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    statement_id        UUID NOT NULL REFERENCES bank_statements(id) ON DELETE CASCADE,
    line_date           DATE NOT NULL,
    description         TEXT NOT NULL,
    reference           TEXT,
    debit               NUMERIC(20,2) NOT NULL DEFAULT 0,
    credit              NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- matching
    matched_transaction_id UUID REFERENCES treasury_transactions(id),
    is_matched          BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX idx_bank_stmt_lines_stmt ON bank_statement_lines(statement_id);
CREATE INDEX idx_bank_stmt_lines_matched ON bank_statement_lines(matched_transaction_id) WHERE matched_transaction_id IS NOT NULL;

-- ── Treasury Settings ──────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS treasury_settings (
    tenant_id                    UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    default_cash_box_id          UUID REFERENCES cash_boxes(id),
    default_bank_account_id      UUID REFERENCES bank_accounts(id),
    default_cheque_receivable_account_id UUID REFERENCES ledger_accounts(id), -- اسناد دریافتنی
    default_cheque_payable_account_id    UUID REFERENCES ledger_accounts(id), -- اسناد پرداختنی
    default_bank_fee_account_id  UUID REFERENCES ledger_accounts(id),         -- کارمزد بانکی
    updated_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Permissions ─────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('treasury:cash_box:read',     'TREASURY', 'cash_box',     'read',     'مشاهده صندوق‌ها'),
  ('treasury:cash_box:create',   'TREASURY', 'cash_box',     'create',   'افزودن صندوق'),
  ('treasury:cash_box:update',   'TREASURY', 'cash_box',     'update',   'ویرایش صندوق'),
  ('treasury:cash_box:delete',   'TREASURY', 'cash_box',     'delete',   'حذف صندوق'),
  ('treasury:bank:read',         'TREASURY', 'bank',         'read',     'مشاهده حساب‌های بانکی'),
  ('treasury:bank:create',       'TREASURY', 'bank',         'create',   'افزودن حساب بانکی'),
  ('treasury:bank:update',       'TREASURY', 'bank',         'update',   'ویرایش حساب بانکی'),
  ('treasury:bank:delete',       'TREASURY', 'bank',         'delete',   'حذف حساب بانکی'),
  ('treasury:cheque:read',       'TREASURY', 'cheque',       'read',     'مشاهده چک‌ها'),
  ('treasury:cheque:create',     'TREASURY', 'cheque',       'create',   'ثبت چک'),
  ('treasury:cheque:update',     'TREASURY', 'cheque',       'update',   'ویرایش چک'),
  ('treasury:cheque:delete',     'TREASURY', 'cheque',       'delete',   'حذف چک'),
  ('treasury:cheque:change_status','TREASURY', 'cheque',     'change_status','تغییر وضعیت چک'),
  ('treasury:transaction:read',  'TREASURY', 'transaction',  'read',     'مشاهده تراکنش‌ها'),
  ('treasury:transaction:create','TREASURY', 'transaction',  'create',   'ثبت تراکنش'),
  ('treasury:transaction:void',  'TREASURY', 'transaction',  'void',     'ابطال تراکنش'),
  ('treasury:transfer:read',     'TREASURY', 'transfer',     'read',     'مشاهده انتقال‌ها'),
  ('treasury:transfer:create',   'TREASURY', 'transfer',     'create',   'ثبت انتقال'),
  ('treasury:transfer:void',     'TREASURY', 'transfer',     'void',     'ابطال انتقال'),
  ('treasury:reconcile:read',    'TREASURY', 'reconcile',    'read',     'مشاهده تطبیق‌ها'),
  ('treasury:reconcile:create',  'TREASURY', 'reconcile',    'create',   'ایجاد تطبیق'),
  ('treasury:reconcile:match',   'TREASURY', 'reconcile',    'match',    'تطبیق تراکنش‌ها'),
  ('treasury:settings:read',     'TREASURY', 'settings',     'read',     'مشاهده تنظیمات'),
  ('treasury:settings:update',   'TREASURY', 'settings',     'update',   'ویرایش تنظیمات'),
  ('treasury:report:read',       'TREASURY', 'report',       'read',     'مشاهده گزارش‌ها')
ON CONFLICT (code) DO NOTHING;

-- اعطا به admin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin' AND p.module_code = 'TREASURY'
ON CONFLICT DO NOTHING;

-- viewer: فقط read
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'viewer'
  AND p.module_code = 'TREASURY' AND p.action = 'read'
ON CONFLICT DO NOTHING;
