-- ════════════════════════════════════════════════════════════════════
-- Migration 000048: POS Cashiers & Sessions
-- ════════════════════════════════════════════════════════════════════
-- Phase A: ساختار پایه برای POS فروشگاهی
--
-- دو حالت پشتیبانی می‌شود:
--   ۱. cashier متصل به user ریکار (user_id NOT NULL) — می‌تواند در پنل
--      مدیریت هم لاگین کند ولی با role محدود
--   ۲. cashier سبک (user_id NULL) — فقط در POS با PIN کار می‌کند،
--      هیچ دسترسی به پنل ندارد
--
-- pos_registers: کش رجیستر فیزیکی (در آینده برای چندشعبه)
-- pos_sessions: شیفت کاری هر صندوقدار (open/close با مغایرت‌گیری)
-- ════════════════════════════════════════════════════════════════════

-- ── Cashiers ───────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_cashiers (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- نمایش و شناسایی
    full_name       VARCHAR(150) NOT NULL,
    display_code    VARCHAR(20)  NOT NULL,        -- کد عددی کوتاه (مثلاً 01, 02)

    -- اتصال اختیاری به user ریکار
    user_id         UUID         REFERENCES users(id) ON DELETE SET NULL,

    -- PIN ۴ تا ۸ رقمی برای ورود سریع (bcrypt hash)
    pin_hash        VARCHAR(255) NOT NULL,

    -- وضعیت
    is_active       BOOLEAN      NOT NULL DEFAULT TRUE,
    last_login_at   TIMESTAMPTZ,

    -- audit
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by      UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- محدودیت: display_code در سطح tenant یکتا
    CONSTRAINT uq_cashier_code UNIQUE (tenant_id, display_code)
);

CREATE INDEX IF NOT EXISTS idx_cashiers_tenant_active
    ON pos_cashiers(tenant_id, is_active)
    WHERE is_active = TRUE;

CREATE INDEX IF NOT EXISTS idx_cashiers_user
    ON pos_cashiers(user_id)
    WHERE user_id IS NOT NULL;

COMMENT ON TABLE pos_cashiers IS
    'صندوقداران فروشگاه — می‌توانند user ریکار باشند یا کاربر سبک با PIN';
COMMENT ON COLUMN pos_cashiers.user_id IS
    'اختیاری: اگر صندوقدار حساب ریکار دارد. NULL = کاربر سبک';
COMMENT ON COLUMN pos_cashiers.pin_hash IS
    'bcrypt hash از PIN ۴ تا ۸ رقمی';

-- ── Registers (صندوق فیزیکی) ──────────────────────────────────────
-- در فاز A یک register پیش‌فرض برای هر tenant ساخته می‌شود.
-- در فاز B (چندشعبه) چند register خواهیم داشت.
CREATE TABLE IF NOT EXISTS pos_registers (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    name            VARCHAR(100) NOT NULL,         -- مثلاً "صندوق اصلی"، "صندوق ۲"
    code            VARCHAR(20)  NOT NULL,         -- مثلاً R01, R02

    -- حساب‌های پیش‌فرض برای posting خودکار
    cash_account_id      UUID    REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    card_account_id      UUID    REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    revenue_account_id   UUID    REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    vat_account_id       UUID    REFERENCES ledger_accounts(id) ON DELETE SET NULL,

    -- شعبه (آینده — فاز B)
    branch_id       UUID,  -- بدون FK چون branch table بعداً ساخته می‌شود

    is_active       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_register_code UNIQUE (tenant_id, code)
);

CREATE INDEX IF NOT EXISTS idx_registers_tenant_active
    ON pos_registers(tenant_id, is_active)
    WHERE is_active = TRUE;

COMMENT ON TABLE pos_registers IS
    'صندوق‌های فیزیکی فروشگاه — هر شیفت روی یک register است';

-- ── Sessions (شیفت کاری) ──────────────────────────────────────────
CREATE TABLE IF NOT EXISTS pos_sessions (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    register_id     UUID         NOT NULL REFERENCES pos_registers(id) ON DELETE RESTRICT,
    cashier_id      UUID         NOT NULL REFERENCES pos_cashiers(id) ON DELETE RESTRICT,

    -- زمان‌بندی
    opened_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    closed_at       TIMESTAMPTZ,

    -- موجودی نقد در زمان افتتاحیه (شمارش دستی صندوقدار)
    opening_cash    NUMERIC(18,2) NOT NULL,

    -- موجودی نقد شمارش شده در زمان بستن (دستی)
    closing_cash_counted NUMERIC(18,2),

    -- موجودی نقد محاسبه شده توسط سیستم (opening + cash_sales - cash_payouts)
    closing_cash_expected NUMERIC(18,2),

    -- مغایرت (closing_cash_counted - closing_cash_expected)
    -- منفی = کسری، مثبت = اضافه
    cash_variance   NUMERIC(18,2),

    -- خلاصه‌ی شیفت (snapshot هنگام بستن — برای گزارش‌های آینده)
    total_sales     NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_cash      NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_card      NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_cheque    NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_other     NUMERIC(18,2) NOT NULL DEFAULT 0,
    sales_count     INTEGER       NOT NULL DEFAULT 0,

    -- یادداشت‌ها (دلیل مغایرت و ...)
    notes           TEXT,

    -- audit
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- یک register در هر لحظه فقط یک session باز می‌تواند داشته باشد
    -- partial unique index برای enforce این قاعده
    CONSTRAINT chk_closed_after_opened CHECK (closed_at IS NULL OR closed_at >= opened_at)
);

-- در هر register فقط یک session open همزمان
CREATE UNIQUE INDEX IF NOT EXISTS uq_session_register_open
    ON pos_sessions(register_id)
    WHERE closed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sessions_tenant_opened
    ON pos_sessions(tenant_id, opened_at DESC);

CREATE INDEX IF NOT EXISTS idx_sessions_cashier
    ON pos_sessions(cashier_id, opened_at DESC);

COMMENT ON TABLE pos_sessions IS
    'شیفت کاری صندوقدار — از افتتاح تا بستن صندوق';
COMMENT ON COLUMN pos_sessions.cash_variance IS
    'مغایرت نقدی: counted - expected. منفی=کسری، مثبت=اضافه';

-- ── ساخت register پیش‌فرض برای tenant های موجود ───────────────────
-- این کار را در migration نمی‌کنیم؛ موقع اولین استفاده در usecase ساخته می‌شود.
