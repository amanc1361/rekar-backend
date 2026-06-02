-- ════════════════════════════════════════════════════════════════════
-- Migration 000036: POS (Point of Sale) System
-- ════════════════════════════════════════════════════════════════════
-- مدیریت دستگاه‌های POS، تراکنش‌های روزانه، و تسویه با بانک
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) Dimension Type جدید برای POS devices
-- ──────────────────────────────────────────────────────────────────
INSERT INTO dimension_types (tenant_id, code, name, sort_order)
SELECT t.id, 'pos_device', 'دستگاه POS', 10
FROM tenants t
WHERE NOT EXISTS (
  SELECT 1 FROM dimension_types dt
  WHERE dt.tenant_id = t.id AND dt.code = 'pos_device'
)
ON CONFLICT DO NOTHING;

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول pos_devices — دستگاه‌های POS
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_devices (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    name                     VARCHAR(100) NOT NULL,           -- مثلاً «POS اصلی فروشگاه»
    terminal_id              VARCHAR(50),                     -- شناسه دستگاه از بانک
    merchant_id              VARCHAR(50),                     -- شناسه پذیرنده
    bank_name                VARCHAR(100),                    -- بانک صادرکننده

    -- حساب بانکی مقصد تسویه (where settlement lands)
    bank_account_id          UUID NOT NULL REFERENCES bank_accounts(id) ON DELETE RESTRICT,

    -- حساب طلب از POS (اختیاری — اگر null باشد از tenant_settings استفاده می‌شود)
    receivable_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,

    -- floating_sub متناظر (برای ردیابی per-device در اسناد)
    floating_sub_id          UUID REFERENCES floating_subs(id) ON DELETE SET NULL,

    -- متادیتا
    is_active                BOOLEAN NOT NULL DEFAULT TRUE,
    notes                    TEXT,

    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, name),
    UNIQUE(tenant_id, terminal_id) DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX IF NOT EXISTS idx_pos_devices_tenant
  ON pos_devices(tenant_id, is_active);
CREATE INDEX IF NOT EXISTS idx_pos_devices_bank_account
  ON pos_devices(bank_account_id);

COMMENT ON TABLE pos_devices IS
  'دستگاه‌های POS متعلق به tenant — هر یک به یک حساب بانکی متصل است';

-- ──────────────────────────────────────────────────────────────────
-- ۳) جدول pos_transactions — تراکنش‌های POS
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_transactions (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id           UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,

    -- مرتبط با کدام دستگاه
    device_id                UUID NOT NULL REFERENCES pos_devices(id) ON DELETE RESTRICT,

    -- زمان تراکنش
    transaction_date         DATE NOT NULL,
    transaction_time         TIME,

    -- مبلغ
    amount                   DECIMAL(20, 4) NOT NULL CHECK (amount > 0),
    currency_code            VARCHAR(3) NOT NULL DEFAULT 'IRR',

    -- شناسه‌های مرجع
    reference_number         VARCHAR(50),                     -- RRN
    terminal_ref             VARCHAR(50),                     -- شماره پیگیری
    card_mask                VARCHAR(20),                     -- ۶ رقم اول + ۴ رقم آخر

    -- وضعیت
    -- pending: ثبت شده، منتظر تسویه
    -- settled: با bank transaction تطبیق داده شده
    -- reversed: برگشت خورده (مشتری return کرد یا cancel شد)
    -- cancelled: ابطال (قبل از پایان روز)
    status                   TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'settled', 'reversed', 'cancelled')),

    -- ارتباط optional با فاکتور یا مشتری
    related_invoice_id       UUID,                            -- بدون FK چون می‌تواند sales_doc یا purchases_doc باشد
    related_invoice_type     TEXT CHECK (related_invoice_type IN ('sales', 'purchase', NULL)),
    related_customer_id      UUID REFERENCES floating_subs(id) ON DELETE SET NULL,

    -- سند ژورنال متناظر (طلب از POS بدهکار، درآمد بستانکار)
    journal_entry_id         UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- سند ژورنال reverse در صورت وجود
    reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- وقتی تسویه شد، settlement_id پر می‌شود
    settlement_id            UUID,                            -- FK در migration بعدی pos_settlements

    -- منبع ورود
    -- manual | file | api
    imported_from            TEXT NOT NULL DEFAULT 'manual'
        CHECK (imported_from IN ('manual', 'file', 'api')),
    import_batch_id          UUID,                            -- group import in one batch

    description              TEXT,
    notes                    TEXT,

    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- جلوگیری از duplicate در یک device با reference number
    UNIQUE(tenant_id, device_id, reference_number)
);

CREATE INDEX IF NOT EXISTS idx_pos_tx_tenant_date
  ON pos_transactions(tenant_id, transaction_date DESC);
CREATE INDEX IF NOT EXISTS idx_pos_tx_device
  ON pos_transactions(device_id, transaction_date DESC);
CREATE INDEX IF NOT EXISTS idx_pos_tx_status
  ON pos_transactions(tenant_id, status, transaction_date);
CREATE INDEX IF NOT EXISTS idx_pos_tx_settlement
  ON pos_transactions(settlement_id) WHERE settlement_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_pos_tx_pending
  ON pos_transactions(tenant_id, device_id, transaction_date)
  WHERE status = 'pending';

COMMENT ON TABLE pos_transactions IS
  'تراکنش‌های POS — هر کارت کشیدن یک رکورد';

-- ──────────────────────────────────────────────────────────────────
-- ۴) جدول pos_settlements — تسویه POS با بانک
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_settlements (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id           UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,

    -- تاریخ تسویه (روز واریز به بانک)
    settlement_date          DATE NOT NULL,

    -- دستگاه (در صورت تسویه per device) یا null (در صورت multi-device)
    device_id                UUID REFERENCES pos_devices(id) ON DELETE RESTRICT,

    -- حساب بانکی مقصد
    bank_account_id          UUID NOT NULL REFERENCES bank_accounts(id) ON DELETE RESTRICT,

    -- bank_transaction متناظر (که حالا match شده)
    bank_transaction_id      UUID REFERENCES bank_transactions(id) ON DELETE SET NULL,

    -- مبالغ
    gross_amount             DECIMAL(20, 4) NOT NULL,         -- جمع تراکنش‌های POS
    fee_amount               DECIMAL(20, 4) NOT NULL DEFAULT 0,
    net_amount               DECIMAL(20, 4) NOT NULL,         -- = bank_transaction.amount

    -- سند ژورنال متناظر تسویه
    -- Dr. بانک, Dr. کارمزد, Cr. طلب از POS
    journal_entry_id         UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- وضعیت
    -- matched: تأیید نهایی شده
    -- disputed: اختلاف (gross - fee != net)
    status                   TEXT NOT NULL DEFAULT 'matched'
        CHECK (status IN ('matched', 'disputed')),

    notes                    TEXT,

    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by               UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_pos_settlements_tenant
  ON pos_settlements(tenant_id, settlement_date DESC);
CREATE INDEX IF NOT EXISTS idx_pos_settlements_device
  ON pos_settlements(device_id, settlement_date DESC);
CREATE INDEX IF NOT EXISTS idx_pos_settlements_bank_tx
  ON pos_settlements(bank_transaction_id)
  WHERE bank_transaction_id IS NOT NULL;

COMMENT ON TABLE pos_settlements IS
  'تسویه POS با بانک — معمولاً جمع چند تراکنش POS با یک bank transaction match می‌شود';

-- حالا FK مربوط به settlement_id در pos_transactions را اضافه می‌کنیم
ALTER TABLE pos_transactions
  ADD CONSTRAINT fk_pos_tx_settlement
  FOREIGN KEY (settlement_id) REFERENCES pos_settlements(id) ON DELETE SET NULL;

-- ──────────────────────────────────────────────────────────────────
-- ۵) جدول pos_settlement_items — رابطه N-to-1
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_settlement_items (
    settlement_id            UUID NOT NULL REFERENCES pos_settlements(id) ON DELETE CASCADE,
    transaction_id           UUID NOT NULL REFERENCES pos_transactions(id) ON DELETE RESTRICT,
    amount                   DECIMAL(20, 4) NOT NULL,         -- معمولاً = transaction.amount

    PRIMARY KEY (settlement_id, transaction_id)
);

CREATE INDEX IF NOT EXISTS idx_pos_settlement_items_tx
  ON pos_settlement_items(transaction_id);

-- ──────────────────────────────────────────────────────────────────
-- ۶) تنظیمات tenant — حساب‌های پیش‌فرض
-- ──────────────────────────────────────────────────────────────────
ALTER TABLE tenant_settings
  ADD COLUMN IF NOT EXISTS pos_receivable_account_id UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS pos_fee_account_id        UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS pos_revenue_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL;

COMMENT ON COLUMN tenant_settings.pos_receivable_account_id IS
  'حساب پیش‌فرض «طلب از POS» — هنگام ثبت هر تراکنش بدهکار می‌شود';
COMMENT ON COLUMN tenant_settings.pos_fee_account_id IS
  'حساب «کارمزد POS» — هنگام تسویه با کارمزد بدهکار می‌شود';
COMMENT ON COLUMN tenant_settings.pos_revenue_account_id IS
  'حساب پیش‌فرض «درآمد فروش POS» — هنگام ثبت هر تراکنش بستانکار می‌شود (اگر به فاکتور متصل نیست)';

-- ──────────────────────────────────────────────────────────────────
-- ۷) View — جمع روزانه per device
-- ──────────────────────────────────────────────────────────────────
CREATE OR REPLACE VIEW v_pos_daily_summary AS
SELECT
    tenant_id,
    device_id,
    transaction_date,
    COUNT(*) AS transaction_count,
    SUM(amount) AS total_amount,
    SUM(CASE WHEN status = 'pending'   THEN amount ELSE 0 END) AS pending_amount,
    SUM(CASE WHEN status = 'settled'   THEN amount ELSE 0 END) AS settled_amount,
    SUM(CASE WHEN status = 'reversed'  THEN amount ELSE 0 END) AS reversed_amount,
    SUM(CASE WHEN status = 'cancelled' THEN amount ELSE 0 END) AS cancelled_amount
FROM pos_transactions
GROUP BY tenant_id, device_id, transaction_date;

COMMENT ON VIEW v_pos_daily_summary IS
  'جمع روزانه تراکنش‌های POS per device — برای dashboard و گزارش';

-- ──────────────────────────────────────────────────────────────────
-- ۸) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('POS', 'دستگاه‌های POS', 'مدیریت دستگاه‌های کارتخوان، تراکنش‌ها و تسویه‌ها', 12, TRUE)
ON CONFLICT (code) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  sort_order = EXCLUDED.sort_order,
  is_active = EXCLUDED.is_active;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:pos:read',           'POS', 'pos', 'read',     'مشاهده POS'),
  ('acc:pos:device:manage',  'POS', 'pos_device', 'manage', 'مدیریت دستگاه‌های POS'),
  ('acc:pos:tx:manage',      'POS', 'pos_tx',     'manage', 'ثبت/ویرایش تراکنش POS'),
  ('acc:pos:tx:delete',      'POS', 'pos_tx',     'delete', 'حذف تراکنش POS'),
  ('acc:pos:settle',         'POS', 'pos_settle', 'execute','اجرای تسویه POS')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:pos:read', 'acc:pos:device:manage',
    'acc:pos:tx:manage', 'acc:pos:tx:delete', 'acc:pos:settle'
  )
ON CONFLICT DO NOTHING;
