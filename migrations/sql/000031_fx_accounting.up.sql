-- ════════════════════════════════════════════════════════════════════
-- Migration 000031: Foreign Exchange (FX) Accounting
-- — مدیریت تنظیمات حسابداری ارزی
-- — تعریف حساب‌های ویژه سود/زیان تسعیر ارز
-- — جدول revaluation history (تاریخچه تجدید ارزیابی ارز)
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) تنظیمات FX در tenant_settings
-- ──────────────────────────────────────────────────────────────────
-- کدام حساب برای سود تسعیر استفاده شود و کدام برای زیان
ALTER TABLE tenant_settings
  ADD COLUMN IF NOT EXISTS fx_gain_account_id  UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS fx_loss_account_id  UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS rate_source         TEXT NOT NULL DEFAULT 'manual'
    CHECK (rate_source IN ('manual', 'cbi', 'tgju'));  -- منبع نرخ ارز

COMMENT ON COLUMN tenant_settings.fx_gain_account_id IS
  'حساب سود تسعیر ارز (درآمد) — برای ثبت اتوماتیک سود حاصل از تغییر نرخ';
COMMENT ON COLUMN tenant_settings.fx_loss_account_id IS
  'حساب زیان تسعیر ارز (هزینه) — برای ثبت اتوماتیک زیان حاصل از تغییر نرخ';
COMMENT ON COLUMN tenant_settings.rate_source IS
  'منبع نرخ ارز: manual=دستی، cbi=بانک مرکزی، tgju=طلا و جواهر';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول fx_revaluations — تاریخچه تجدید ارزیابی
-- ──────────────────────────────────────────────────────────────────
-- هر بار که در پایان دوره revaluation اجرا می‌شود، یک رکورد ثبت می‌شود
CREATE TABLE IF NOT EXISTS fx_revaluations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id    UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    -- زمان revaluation
    revaluation_date  DATE NOT NULL,
    -- نرخ‌های استفاده‌شده (snapshot)
    rates_snapshot    JSONB NOT NULL DEFAULT '{}',  -- {USD: 850000, EUR: 920000, ...}
    -- نتایج
    total_gain        DECIMAL(20, 4) NOT NULL DEFAULT 0,
    total_loss        DECIMAL(20, 4) NOT NULL DEFAULT 0,
    net_amount        DECIMAL(20, 4) NOT NULL DEFAULT 0,  -- gain - loss
    -- سند ایجاد شده
    journal_entry_id  UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    -- وضعیت
    status            TEXT NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'executed', 'cancelled')),
    notes             TEXT,
    -- audit
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    executed_at       TIMESTAMPTZ,
    executed_by       UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_fx_reval_tenant_fy
  ON fx_revaluations(tenant_id, fiscal_year_id, revaluation_date DESC);
CREATE INDEX IF NOT EXISTS idx_fx_reval_status
  ON fx_revaluations(tenant_id, status);

COMMENT ON TABLE fx_revaluations IS
  'تاریخچه تجدید ارزیابی ارز — هر بار محاسبه FX gain/loss در پایان دوره';

-- ──────────────────────────────────────────────────────────────────
-- ۳) جدول fx_revaluation_lines — جزئیات هر revaluation
-- ──────────────────────────────────────────────────────────────────
-- نشان می‌دهد هر حساب ارزی چقدر سود/زیان تسعیر داشته
CREATE TABLE IF NOT EXISTS fx_revaluation_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    revaluation_id      UUID NOT NULL REFERENCES fx_revaluations(id) ON DELETE CASCADE,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    -- حساب ارزی
    account_id          UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    currency_code       VARCHAR(3) NOT NULL,
    -- ارزش پیش از تسعیر
    fc_balance          DECIMAL(20, 4) NOT NULL,    -- مانده به ارز خارجی
    old_irr_balance     DECIMAL(20, 4) NOT NULL,    -- معادل ریالی فعلی (بدون تسعیر)
    -- ارزش پس از تسعیر
    new_rate            DECIMAL(28, 8) NOT NULL,    -- نرخ جدید
    new_irr_balance     DECIMAL(20, 4) NOT NULL,    -- معادل ریالی جدید
    -- تفاوت (مثبت = سود، منفی = زیان)
    difference          DECIMAL(20, 4) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_fx_lines_reval ON fx_revaluation_lines(revaluation_id);
CREATE INDEX IF NOT EXISTS idx_fx_lines_account ON fx_revaluation_lines(tenant_id, account_id);

-- ──────────────────────────────────────────────────────────────────
-- ۴) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:currency:read',       'ACC', 'currency',     'read',    'مشاهده ارزها و نرخ ارز'),
  ('acc:currency:manage',     'ACC', 'currency',     'manage',  'مدیریت ارزها و نرخ ارز'),
  ('acc:fx:revaluate',        'ACC', 'fx',           'revaluate', 'اجرای تجدید ارزیابی ارز (FX revaluation)'),
  ('acc:fx:settings',         'ACC', 'fx',           'settings',  'تنظیمات حسابداری ارزی')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN ('acc:currency:read', 'acc:currency:manage', 'acc:fx:revaluate', 'acc:fx:settings')
ON CONFLICT DO NOTHING;
