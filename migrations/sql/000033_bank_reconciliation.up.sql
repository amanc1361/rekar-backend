-- ════════════════════════════════════════════════════════════════════
-- Migration 000033: Bank Reconciliation
-- — تعریف حساب بانکی (اتصال به ledger_account)
-- — import صورتحساب + تراکنش‌ها
-- — تطبیق با خطوط دفتر + دوره‌بندی مغایرت
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) جدول bank_accounts — تعریف حساب بانکی فیزیکی
-- ──────────────────────────────────────────────────────────────────
-- توجه: این جدول در migration 015 (treasury) با schema ساده‌تری
-- ساخته شده. اینجا ابتدا CREATE IF NOT EXISTS برای محیط‌های جدید،
-- سپس ALTER TABLE ADD COLUMN IF NOT EXISTS برای محیط‌های موجود
-- که schema قدیمی دارند.
CREATE TABLE IF NOT EXISTS bank_accounts (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ledger_account_id  UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,

    -- اطلاعات بانک
    bank_name          VARCHAR(100) NOT NULL,            -- "بانک ملت"
    branch_name        VARCHAR(100),
    account_number     VARCHAR(50) NOT NULL,             -- شماره حساب
    iban               VARCHAR(34),                       -- IR000123456...
    card_number        VARCHAR(20),                       -- ۱۶ رقم — اختیاری

    -- ارز حساب
    currency_code      VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- وضعیت
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    opening_balance    DECIMAL(20, 4) NOT NULL DEFAULT 0,
    opening_date       DATE NOT NULL DEFAULT CURRENT_DATE,
    notes              TEXT,

    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, account_number),
    UNIQUE(tenant_id, ledger_account_id) -- یک ledger ← یک bank account
);

-- محیط‌های قدیمی (post-015): ستون‌های گمشده را اضافه کن
ALTER TABLE bank_accounts ADD COLUMN IF NOT EXISTS opening_date DATE NOT NULL DEFAULT CURRENT_DATE;
ALTER TABLE bank_accounts ALTER COLUMN opening_balance TYPE DECIMAL(20,4);
-- ledger_account_id ممکن است در 015 nullable بوده — در 033 NOT NULL لازم است
-- ولی اگر داده موجود است که null دارد، نمی‌توان NOT NULL کرد. در این حالت silent rely بر app validation.

CREATE INDEX IF NOT EXISTS idx_bank_accounts_tenant ON bank_accounts(tenant_id);

COMMENT ON TABLE bank_accounts IS
  'حساب‌های بانکی فیزیکی — هر کدام به یک حساب در سرفصل متصل است';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول bank_statements — هدر صورتحساب
-- ──────────────────────────────────────────────────────────────────
-- توجه: این جدول هم در 015 (treasury) با schema ساده‌تری ساخته شده.
-- ستون‌های source و status در 015 نبودند و باید با ALTER اضافه شوند.
CREATE TABLE IF NOT EXISTS bank_statements (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bank_account_id   UUID NOT NULL REFERENCES bank_accounts(id) ON DELETE CASCADE,

    -- دوره
    period_start      DATE NOT NULL,
    period_end        DATE NOT NULL,

    -- مانده بانک
    opening_balance   DECIMAL(20, 4) NOT NULL,
    closing_balance   DECIMAL(20, 4) NOT NULL,

    -- منبع import
    source            TEXT NOT NULL DEFAULT 'manual'
                      CHECK (source IN ('manual', 'csv_import', 'api')),
    source_file_name  VARCHAR(255),

    -- وضعیت
    status            TEXT NOT NULL DEFAULT 'open'
                      CHECK (status IN ('open', 'reconciled', 'cancelled')),

    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,

    CHECK (period_end >= period_start)
);

-- محیط‌های قدیمی (post-015): ستون‌های گمشده را اضافه کن
ALTER TABLE bank_statements ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE bank_statements ADD COLUMN IF NOT EXISTS source_file_name VARCHAR(255);
ALTER TABLE bank_statements ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'open';

-- CHECK constraint ها idempotent — حذف اگر هست، سپس اضافه
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'bank_statements_source_check'
  ) THEN
    ALTER TABLE bank_statements
      ADD CONSTRAINT bank_statements_source_check
      CHECK (source IN ('manual', 'csv_import', 'api'));
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'bank_statements_status_check'
  ) THEN
    ALTER TABLE bank_statements
      ADD CONSTRAINT bank_statements_status_check
      CHECK (status IN ('open', 'reconciled', 'cancelled'));
  END IF;
END$$;

CREATE INDEX IF NOT EXISTS idx_bank_statements_tenant_acc
  ON bank_statements(tenant_id, bank_account_id, period_end DESC);
CREATE INDEX IF NOT EXISTS idx_bank_statements_status
  ON bank_statements(tenant_id, status);

-- ──────────────────────────────────────────────────────────────────
-- ۳) جدول bank_transactions — تراکنش‌های بانک
-- ──────────────────────────────────────────────────────────────────
-- هر تراکنش = یک ردیف از صورتحساب بانک
CREATE TABLE IF NOT EXISTS bank_transactions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    statement_id      UUID NOT NULL REFERENCES bank_statements(id) ON DELETE CASCADE,
    bank_account_id   UUID NOT NULL REFERENCES bank_accounts(id) ON DELETE CASCADE,

    -- اطلاعات تراکنش
    transaction_date  DATE NOT NULL,
    value_date        DATE, -- تاریخ valeur (در ایران معمولاً یک‌سان با transaction_date)

    -- مبلغ (یکی از دو پر می‌شود)
    debit_amount      DECIMAL(20, 4) NOT NULL DEFAULT 0,   -- برداشت از حساب
    credit_amount     DECIMAL(20, 4) NOT NULL DEFAULT 0,   -- واریز به حساب

    -- توضیحات
    description       TEXT,
    reference_number  VARCHAR(100),                         -- شماره پیگیری
    counterparty      VARCHAR(255),                         -- طرف معامله

    -- وضعیت تطبیق
    match_status      TEXT NOT NULL DEFAULT 'unmatched'
                      CHECK (match_status IN ('unmatched', 'matched', 'ignored', 'partial')),

    -- مانده بعد از این تراکنش (در صورتحساب بانک)
    running_balance   DECIMAL(20, 4),

    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (debit_amount >= 0 AND credit_amount >= 0),
    CHECK (NOT (debit_amount > 0 AND credit_amount > 0)),  -- نمی‌توان همزمان debit و credit داشت
    CHECK (debit_amount + credit_amount > 0)              -- باید یکی پر باشد
);

CREATE INDEX IF NOT EXISTS idx_bank_tx_statement ON bank_transactions(statement_id);
CREATE INDEX IF NOT EXISTS idx_bank_tx_unmatched
  ON bank_transactions(tenant_id, bank_account_id, transaction_date)
  WHERE match_status = 'unmatched';
CREATE INDEX IF NOT EXISTS idx_bank_tx_date
  ON bank_transactions(tenant_id, bank_account_id, transaction_date DESC);

COMMENT ON TABLE bank_transactions IS
  'تراکنش‌های صورتحساب بانک — یک ردیف per تراکنش';

-- ──────────────────────────────────────────────────────────────────
-- ۴) جدول bank_match_links — اتصال bank_tx ←→ journal_line
-- ──────────────────────────────────────────────────────────────────
-- یک bank_tx می‌تواند به یک یا چند journal_line متصل شود (partial match)
CREATE TABLE IF NOT EXISTS bank_match_links (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bank_transaction_id UUID NOT NULL REFERENCES bank_transactions(id) ON DELETE CASCADE,
    journal_line_id   UUID NOT NULL REFERENCES journal_lines(id) ON DELETE CASCADE,

    -- مقدار تطبیق‌یافته (می‌تواند کوچک‌تر از مبلغ کل بانک باشد در حالت partial)
    matched_amount    DECIMAL(20, 4) NOT NULL,

    -- نحوه تطبیق
    match_type        TEXT NOT NULL DEFAULT 'manual'
                      CHECK (match_type IN ('auto', 'manual', 'suggested')),
    confidence_score  SMALLINT DEFAULT 100 CHECK (confidence_score >= 0 AND confidence_score <= 100),

    -- audit
    matched_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    matched_by        UUID REFERENCES users(id) ON DELETE SET NULL,

    UNIQUE(bank_transaction_id, journal_line_id)
);

CREATE INDEX IF NOT EXISTS idx_match_bank_tx ON bank_match_links(bank_transaction_id);
CREATE INDEX IF NOT EXISTS idx_match_journal_line ON bank_match_links(journal_line_id);
CREATE INDEX IF NOT EXISTS idx_match_tenant ON bank_match_links(tenant_id);

-- ──────────────────────────────────────────────────────────────────
-- ۵) جدول bank_reconciliations — دوره مغایرت‌گیری
-- ──────────────────────────────────────────────────────────────────
-- وقتی همه تراکنش‌های یک statement تطبیق داده شدند، می‌توان آن را reconcile کرد
CREATE TABLE IF NOT EXISTS bank_reconciliations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bank_account_id   UUID NOT NULL REFERENCES bank_accounts(id) ON DELETE CASCADE,
    statement_id      UUID NOT NULL REFERENCES bank_statements(id) ON DELETE RESTRICT,

    -- snapshot از وضعیت در زمان reconcile
    reconciliation_date     DATE NOT NULL,
    bank_closing_balance    DECIMAL(20, 4) NOT NULL,     -- مانده بانک
    ledger_closing_balance  DECIMAL(20, 4) NOT NULL,     -- مانده دفتر
    difference              DECIMAL(20, 4) NOT NULL,     -- اختلاف
    total_matched           DECIMAL(20, 4) NOT NULL,
    total_unmatched         DECIMAL(20, 4) NOT NULL,

    -- آیتم‌های مغایر (یادداشت توضیحی)
    notes             TEXT,
    status            TEXT NOT NULL DEFAULT 'completed'
                      CHECK (status IN ('completed', 'cancelled')),

    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,

    UNIQUE(statement_id)
);

CREATE INDEX IF NOT EXISTS idx_reconciliations_account
  ON bank_reconciliations(tenant_id, bank_account_id, reconciliation_date DESC);

-- ──────────────────────────────────────────────────────────────────
-- ۶) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:bank_account:read',      'ACC', 'bank_account',   'read',     'مشاهده حساب‌های بانکی'),
  ('acc:bank_account:manage',    'ACC', 'bank_account',   'manage',   'مدیریت حساب‌های بانکی'),
  ('acc:bank_statement:read',    'ACC', 'bank_statement', 'read',     'مشاهده صورتحساب بانک'),
  ('acc:bank_statement:manage',  'ACC', 'bank_statement', 'manage',   'بارگذاری/ویرایش صورتحساب'),
  ('acc:bank_match:manage',      'ACC', 'bank_match',     'manage',   'تطبیق تراکنش با دفتر'),
  ('acc:bank_reconcile:execute', 'ACC', 'bank_reconcile', 'execute',  'اجرای مغایرت‌گیری نهایی')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:bank_account:read', 'acc:bank_account:manage',
    'acc:bank_statement:read', 'acc:bank_statement:manage',
    'acc:bank_match:manage', 'acc:bank_reconcile:execute'
  )
ON CONFLICT DO NOTHING;
