-- ════════════════════════════════════════════════════════════════════
-- Migration 000034: Cheque Management (مدیریت چک)
-- — چک‌های دریافتی + پرداختی
-- — تاریخچه تغییر وضعیت + سند ژورنال متناظر
-- — تقویم سررسید
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) جدول checks — هدر چک
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS checks (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- جهت چک
    direction           TEXT NOT NULL CHECK (direction IN ('received', 'issued')),

    -- اطلاعات چک
    cheque_number       VARCHAR(30) NOT NULL,
    cheque_serial       VARCHAR(30),                   -- سری (اختیاری)
    amount              DECIMAL(20, 4) NOT NULL CHECK (amount > 0),
    currency_code       VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- تاریخ‌ها
    issue_date          DATE NOT NULL,                 -- تاریخ صدور
    due_date            DATE NOT NULL,                 -- تاریخ سررسید

    -- بانک
    bank_name           VARCHAR(100) NOT NULL,         -- بانک صادرکننده چک
    branch_name         VARCHAR(100),
    -- اگر چک از حساب ما صادر شده (issued)، اینجا bank_account ما متصل می‌شود
    bank_account_id     UUID REFERENCES bank_accounts(id) ON DELETE SET NULL,

    -- طرف چک (مشتری برای received، تامین‌کننده برای issued)
    counterparty_id     UUID REFERENCES floating_subs(id) ON DELETE SET NULL,
    counterparty_name   VARCHAR(255) NOT NULL,         -- اگر floating_sub نبود
    payer_name          VARCHAR(255),                  -- نام صاحب حساب چک (برای received)

    -- وضعیت
    -- received: in_hand | deposited | cleared | bounced | endorsed | returned_to_payer
    -- issued: issued | cleared | bounced | cancelled
    status              TEXT NOT NULL DEFAULT 'in_hand',

    -- ledger account (default از حسابداری) — برای سند خودکار
    notes_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,

    description         TEXT,
    notes               TEXT,

    -- audit
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, direction, cheque_number, bank_name),
    CHECK (due_date >= issue_date)
);

CREATE INDEX IF NOT EXISTS idx_checks_tenant_status
  ON checks(tenant_id, status, due_date);
CREATE INDEX IF NOT EXISTS idx_checks_direction
  ON checks(tenant_id, direction, due_date);
CREATE INDEX IF NOT EXISTS idx_checks_counterparty
  ON checks(tenant_id, counterparty_id);
CREATE INDEX IF NOT EXISTS idx_checks_due_date
  ON checks(tenant_id, due_date) WHERE status NOT IN ('cleared', 'cancelled');

COMMENT ON TABLE checks IS
  'چک‌های دریافتی و پرداختی — هر چک یک رکورد دارد و رویدادهای آن در check_events ثبت می‌شود';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول check_events — تاریخچه رویدادها
-- ──────────────────────────────────────────────────────────────────
-- هر تغییر وضعیت یک رویداد می‌سازد + سند ژورنال متناظر در صورت لزوم
CREATE TABLE IF NOT EXISTS check_events (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    check_id          UUID NOT NULL REFERENCES checks(id) ON DELETE CASCADE,

    -- نوع رویداد
    -- received: deposit | clear | bounce | endorse | return_to_payer | receive
    -- issued: issue | clear | bounce | cancel
    event_type        TEXT NOT NULL,

    event_date        DATE NOT NULL,

    -- اطلاعات اضافی بسته به نوع رویداد
    -- برای deposit: bank_account_id که چک به آن سپرده شده
    -- برای endorse: counterparty_id که چک به او ظهرنویسی شده
    -- برای bounce: reason
    related_bank_account_id UUID REFERENCES bank_accounts(id) ON DELETE SET NULL,
    related_counterparty_id UUID REFERENCES floating_subs(id) ON DELETE SET NULL,
    reason            TEXT,

    -- سند ژورنال متناظر (در صورت ساخته شدن)
    journal_entry_id  UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- مالی
    fee_amount        DECIMAL(20, 4) NOT NULL DEFAULT 0, -- کارمزد (مثلاً برای دسته چک)

    description       TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_check_events_check ON check_events(check_id, created_at);
CREATE INDEX IF NOT EXISTS idx_check_events_tenant ON check_events(tenant_id, event_date DESC);

COMMENT ON TABLE check_events IS
  'تاریخچه رویدادهای هر چک — هر تغییر وضعیت یا اقدام مالی';

-- ──────────────────────────────────────────────────────────────────
-- ۳) تنظیمات پیش‌فرض چک در tenant_settings
-- ──────────────────────────────────────────────────────────────────
-- حساب‌های پیش‌فرض برای صدور سند خودکار
ALTER TABLE tenant_settings
  ADD COLUMN IF NOT EXISTS notes_receivable_account_id UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS notes_payable_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS notes_in_collection_account_id UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL;

COMMENT ON COLUMN tenant_settings.notes_receivable_account_id IS
  'حساب پیش‌فرض اسناد دریافتنی — برای ثبت خودکار چک‌های دریافتی';
COMMENT ON COLUMN tenant_settings.notes_payable_account_id IS
  'حساب پیش‌فرض اسناد پرداختنی — برای ثبت خودکار چک‌های پرداختی';
COMMENT ON COLUMN tenant_settings.notes_in_collection_account_id IS
  'حساب پیش‌فرض اسناد در جریان وصول — برای چک‌های نزد بانک';

-- ──────────────────────────────────────────────────────────────────
-- ۴) View کاربردی — چک‌های نزدیک به سررسید
-- ──────────────────────────────────────────────────────────────────
CREATE OR REPLACE VIEW v_upcoming_checks AS
SELECT
    c.id, c.tenant_id, c.direction, c.cheque_number, c.amount, c.currency_code,
    c.issue_date, c.due_date, c.bank_name, c.counterparty_name, c.status,
    (c.due_date - CURRENT_DATE)::INT AS days_until_due,
    CASE
        WHEN c.due_date < CURRENT_DATE AND c.status IN ('in_hand', 'deposited', 'issued') THEN 'overdue'
        WHEN c.due_date <= CURRENT_DATE + INTERVAL '3 days' THEN 'urgent'
        WHEN c.due_date <= CURRENT_DATE + INTERVAL '7 days' THEN 'soon'
        WHEN c.due_date <= CURRENT_DATE + INTERVAL '30 days' THEN 'upcoming'
        ELSE 'future'
    END AS urgency
FROM checks c
WHERE c.status NOT IN ('cleared', 'cancelled', 'bounced', 'returned_to_payer', 'endorsed');

COMMENT ON VIEW v_upcoming_checks IS
  'چک‌های فعال — با محاسبه سررسید و اولویت';

-- ──────────────────────────────────────────────────────────────────
-- ۵) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:cheque:read',      'ACC', 'cheque', 'read',     'مشاهده چک‌ها'),
  ('acc:cheque:manage',    'ACC', 'cheque', 'manage',   'ثبت و ویرایش چک‌ها'),
  ('acc:cheque:operate',   'ACC', 'cheque', 'operate',  'انجام عملیات روی چک (وصول، برگشت، ظهرنویسی)'),
  ('acc:cheque:delete',    'ACC', 'cheque', 'delete',   'حذف چک')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:cheque:read', 'acc:cheque:manage',
    'acc:cheque:operate', 'acc:cheque:delete'
  )
ON CONFLICT DO NOTHING;
