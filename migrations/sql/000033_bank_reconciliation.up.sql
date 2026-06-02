-- ════════════════════════════════════════════════════════════════════
-- Migration 000033: Bank Reconciliation
-- — تطبیق صورتحساب بانک با خطوط دفتر + دوره‌بندی مغایرت
-- ════════════════════════════════════════════════════════════════════
-- نکته: جداول bank_accounts و bank_statements قبلاً در migration 000015
-- (ماژول خزانه‌داری) ساخته شده‌اند. این migration همان جداول را
-- استفاده (reuse) می‌کند و فقط ستون‌های موردنیاز ماژول حسابداری را
-- به آن‌ها اضافه/تنظیم می‌کند تا هر دو ماژول روی یک مدل مشترک کار کنند.

-- ──────────────────────────────────────────────────────────────────
-- ۱) bank_accounts — تکمیل جدول موجود (000015) برای استفاده‌ی حسابداری
-- ──────────────────────────────────────────────────────────────────
-- ستون opening_date که ماژول حسابداری می‌خواند
ALTER TABLE bank_accounts
  ADD COLUMN IF NOT EXISTS opening_date DATE NOT NULL DEFAULT CURRENT_DATE;

-- ماژول حسابداری هنگام ساخت حساب، code/name را پر نمی‌کند (آن‌ها از
-- ledger_account گرفته می‌شوند)؛ پس این دو ستون باید nullable شوند.
ALTER TABLE bank_accounts ALTER COLUMN code DROP NOT NULL;
ALTER TABLE bank_accounts ALTER COLUMN name DROP NOT NULL;

-- یکتایی‌هایی که منطق ماژول حسابداری به آن‌ها تکیه می‌کند
CREATE UNIQUE INDEX IF NOT EXISTS uq_bank_accounts_tenant_account_number
  ON bank_accounts(tenant_id, account_number);
CREATE UNIQUE INDEX IF NOT EXISTS uq_bank_accounts_tenant_ledger
  ON bank_accounts(tenant_id, ledger_account_id)
  WHERE ledger_account_id IS NOT NULL;

-- ──────────────────────────────────────────────────────────────────
-- ۲) bank_statements — تکمیل جدول موجود (000015)
-- ──────────────────────────────────────────────────────────────────
-- منبع import + نام فایل
ALTER TABLE bank_statements
  ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'manual'
  CHECK (source IN ('manual', 'csv_import', 'api'));
ALTER TABLE bank_statements
  ADD COLUMN IF NOT EXISTS source_file_name VARCHAR(255);

-- وضعیت صورتحساب
ALTER TABLE bank_statements
  ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'open'
  CHECK (status IN ('open', 'reconciled', 'cancelled'));

-- ماژول حسابداری statement_date و created_by را در همه مسیرها پر نمی‌کند
ALTER TABLE bank_statements ALTER COLUMN statement_date DROP NOT NULL;
ALTER TABLE bank_statements ALTER COLUMN created_by DROP NOT NULL;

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
