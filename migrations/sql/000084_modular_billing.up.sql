-- 000084_modular_billing
-- قیمت‌گذاری ماژولی: هر ماژول جدا خریداری و قیمت‌گذاری می‌شود.
--
-- وضعیت قبلی: جدول‌های plans/plan_modules/tenant_subscriptions در
-- migration اول ساخته شده بودند ولی هیچ کدی استفاده‌شان نمی‌کرد، و
-- فقط دو حالت yearly/lifetime داشتند. دسترسی‌ها عملاً دستی از طریق
-- tenant_module_overrides باز و بسته می‌شد.
--
-- این migration آن ساختار را کامل می‌کند:
--   ۱. قیمت پایه‌ی ماهانه + دائمی + پشتیبانی سالانه برای هر ماژول
--   ۲. دوره‌های صورتحساب با ضریب (تخفیف پیش‌پرداخت) — در جدول، نه کد
--   ۳. وابستگی بین ماژول‌ها (صندوق نیاز به فروش دارد)
--   ۴. سقف‌های قابل فروش (کاربر، فاکتور ماهانه) روی اشتراک

-- ── ۱. قیمت هر ماژول ──────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS module_prices (
    module_code        VARCHAR(20) PRIMARY KEY REFERENCES modules(code) ON DELETE CASCADE,
    -- قیمت پایه‌ی ماهانه؛ دوره‌های بلندتر با ضریب billing_periods حساب می‌شوند
    monthly_price      NUMERIC(15,0) NOT NULL DEFAULT 0 CHECK (monthly_price >= 0),
    -- خرید یک‌باره (اکانت دائمی). NULL = این ماژول دائمی فروخته نمی‌شود
    lifetime_price     NUMERIC(15,0) CHECK (lifetime_price >= 0),
    -- پشتیبانی سالانه‌ی اکانت دائمی — اختیاری است: بدون آن نرم‌افزار
    -- کار می‌کند ولی به‌روزرسانی و پشتیبانی داده نمی‌شود
    annual_support_fee NUMERIC(15,0) CHECK (annual_support_fee >= 0),
    -- ماژول هسته: اجباری، در سبد قابل حذف نیست
    is_core            BOOLEAN NOT NULL DEFAULT FALSE,
    -- در فهرست خرید نمایش داده شود؟ (ماژول در حال توسعه = FALSE)
    is_purchasable     BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── ۲. دوره‌های صورتحساب ──────────────────────────────────────────
-- ضریب در جدول است نه کد: تغییر تخفیف کمپین بدون deploy.
CREATE TABLE IF NOT EXISTS billing_periods (
    code          VARCHAR(20) PRIMARY KEY,
    name          VARCHAR(60) NOT NULL,
    months        SMALLINT NOT NULL CHECK (months > 0),
    -- ضریب قیمت: ماهانه×ضریب = قیمت دوره. کمتر از months یعنی تخفیف.
    price_factor  NUMERIC(6,3) NOT NULL CHECK (price_factor > 0),
    sort_order    SMALLINT NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE
);

INSERT INTO billing_periods (code, name, months, price_factor, sort_order) VALUES
    ('monthly',   'ماهانه',    1,  1.000, 1),
    ('quarterly', 'سه‌ماهه',   3,  2.850, 2),
    ('biannual',  'شش‌ماهه',   6,  5.400, 3),
    ('annual',    'سالانه',   12, 10.200, 4)
ON CONFLICT (code) DO NOTHING;

-- ── ۳. وابستگی ماژول‌ها ───────────────────────────────────────────
-- در دیتابیس است نه کد، تا هم backend اعتبارسنجی کند و هم UI بتواند
-- پیش‌نیازها را خودکار به سبد اضافه کند.
CREATE TABLE IF NOT EXISTS module_dependencies (
    module_code  VARCHAR(20) NOT NULL REFERENCES modules(code) ON DELETE CASCADE,
    requires     VARCHAR(20) NOT NULL REFERENCES modules(code) ON DELETE CASCADE,
    PRIMARY KEY (module_code, requires),
    CHECK (module_code <> requires)
);

-- ── ۴. گسترش اشتراک مستأجر ────────────────────────────────────────
ALTER TABLE tenant_subscriptions
    ADD COLUMN IF NOT EXISTS billing_period   VARCHAR(20) REFERENCES billing_periods(code),
    ADD COLUMN IF NOT EXISTS support_until    TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS is_trial         BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS auto_renew       BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS cancelled_at     TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS note             TEXT;

-- billing_type جدید: monthly | quarterly | biannual | annual | lifetime | trial
ALTER TABLE tenant_subscriptions DROP CONSTRAINT IF EXISTS tenant_subscriptions_billing_type_check;
ALTER TABLE tenant_subscriptions
    ADD CONSTRAINT tenant_subscriptions_billing_type_check
    CHECK (billing_type IN ('monthly','quarterly','biannual','annual','yearly','lifetime','trial'));

-- ── ۵. سقف‌های قابل فروش ──────────────────────────────────────────
-- همان چیزی که اجازه می‌دهد به خرده‌فروش ارزان و به شرکت متوسط گران‌تر
-- بفروشیم، بدون اینکه ماژول کم کنیم.
CREATE TABLE IF NOT EXISTS tenant_limits (
    tenant_id        UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    max_users        INT,  -- NULL = نامحدود
    max_invoices_mo  INT,
    max_storage_mb   INT,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_subs_expiry
    ON tenant_subscriptions(expires_at) WHERE is_active = TRUE;

COMMENT ON TABLE module_prices IS 'قیمت پایه‌ی ماژول‌ها — ماهانه، دائمی، پشتیبانی سالانه';
COMMENT ON COLUMN billing_periods.price_factor IS 'ماهانه×ضریب = قیمت دوره؛ کمتر از months یعنی تخفیف پیش‌پرداخت';
COMMENT ON COLUMN module_prices.annual_support_fee IS 'اختیاری — بدون تمدید، نرم‌افزار کار می‌کند ولی به‌روزرسانی نمی‌گیرد';
