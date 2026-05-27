-- ─────────────────────────────────────────────────────────────────
-- 000017: ماژول اشتراک — پلن‌ها، اشتراک‌ها، پرداخت‌ها (زرین‌پال)
-- ─────────────────────────────────────────────────────────────────

-- پلن‌های قابل خرید
CREATE TABLE subscription_plans (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code         VARCHAR(50) NOT NULL UNIQUE,    -- 'basic' | 'pro' | 'enterprise'
    name         VARCHAR(100) NOT NULL,
    description  TEXT,
    -- مدت اشتراک به روز (مثلاً 30، 365)
    duration_days INT NOT NULL,
    -- قیمت به ریال
    price_irr    BIGINT NOT NULL,
    -- آیا این پلن قابل خرید است (یا فقط داخلی)
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    -- محدودیت‌های پلن (JSON)
    -- مثال: {"max_users": 5, "max_invoices_per_month": 100, "moadiyan": true, "treasury": true}
    limits       JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- ترتیب نمایش
    display_order INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- وضعیت اشتراک
CREATE TYPE subscription_status AS ENUM (
    'trial',        -- در حال trial دو هفته‌ای (پلن ندارد)
    'active',       -- اشتراک فعال و پرداخت‌شده
    'expired',      -- منقضی شده، نیاز به تمدید
    'cancelled'     -- لغو شده توسط کاربر
);

-- اشتراک‌های هر شرکت
CREATE TABLE subscriptions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    -- اشتراک فعلی به کدام پلن متصل است (NULL = trial)
    plan_id     UUID REFERENCES subscription_plans(id) ON DELETE RESTRICT,
    status      subscription_status NOT NULL DEFAULT 'trial',
    -- بازه اشتراک
    trial_starts_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    trial_ends_at   TIMESTAMPTZ NOT NULL,
    current_period_start TIMESTAMPTZ,
    current_period_end   TIMESTAMPTZ,
    -- آیا قبلاً trial گرفته (تا نتواند دوباره trial بگیرد بعد از خرید)
    has_used_trial BOOLEAN NOT NULL DEFAULT TRUE,
    -- ابطال
    cancelled_at TIMESTAMPTZ,
    cancel_reason TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (tenant_id)
);

CREATE INDEX idx_subscriptions_status ON subscriptions(status);
CREATE INDEX idx_subscriptions_trial_ends ON subscriptions(trial_ends_at);
CREATE INDEX idx_subscriptions_period_end ON subscriptions(current_period_end);

-- وضعیت پرداخت
CREATE TYPE payment_status AS ENUM (
    'pending',      -- ایجاد شده، در انتظار رفتن کاربر به درگاه
    'redirected',   -- کاربر به درگاه فرستاده شد
    'paid',         -- موفق
    'failed',       -- ناموفق (انصراف یا خطا)
    'verified',     -- تأیید نهایی شده، اشتراک فعال شد
    'refunded'      -- بازگشت داده شده
);

-- پرداخت‌های اشتراک
CREATE TABLE subscription_payments (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    plan_id       UUID NOT NULL REFERENCES subscription_plans(id) ON DELETE RESTRICT,
    -- مبلغ قابل پرداخت (به ریال)
    amount_irr    BIGINT NOT NULL,
    -- وضعیت
    status        payment_status NOT NULL DEFAULT 'pending',
    -- اطلاعات درگاه زرین‌پال
    gateway       VARCHAR(20) NOT NULL DEFAULT 'zarinpal',
    gateway_authority VARCHAR(100),    -- Authority از زرین‌پال
    gateway_ref_id    VARCHAR(100),    -- RefID پس از تأیید
    gateway_card_pan  VARCHAR(30),
    -- response payload (debug)
    gateway_response  JSONB,
    -- ارجاع به subscription که این پرداخت آن را فعال کرد
    activated_subscription_id UUID REFERENCES subscriptions(id),
    -- زمانبندی
    initiated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at       TIMESTAMPTZ,
    verified_at   TIMESTAMPTZ,
    failed_at     TIMESTAMPTZ,
    failure_reason TEXT,
    -- کاربری که خرید را شروع کرده
    initiated_by  UUID REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subscription_payments_tenant ON subscription_payments(tenant_id);
CREATE INDEX idx_subscription_payments_status ON subscription_payments(status);
CREATE INDEX idx_subscription_payments_authority ON subscription_payments(gateway_authority);

-- تنظیمات زرین‌پال (سطح سیستم، نه tenant) — یک ردیف
CREATE TABLE zarinpal_config (
    id            INT PRIMARY KEY DEFAULT 1,
    merchant_id   VARCHAR(100) NOT NULL DEFAULT '',
    is_sandbox    BOOLEAN NOT NULL DEFAULT TRUE,
    callback_url  VARCHAR(255) NOT NULL DEFAULT '',
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (id = 1)
);

INSERT INTO zarinpal_config (id, merchant_id, is_sandbox) VALUES (1, '', TRUE);

-- ─────────────────────────────────────────────────────────────────
-- Seed plans: پایه، حرفه‌ای، سازمانی (ماهانه)
-- ─────────────────────────────────────────────────────────────────
INSERT INTO subscription_plans (code, name, description, duration_days, price_irr, limits, display_order) VALUES
(
    'basic',
    'پایه',
    'مناسب کسب‌وکارهای کوچک — فروش، خرید و حسابداری پایه',
    30,
    1500000,
    '{"max_users": 3, "max_invoices_per_month": 100, "treasury": true, "moadiyan": false, "advanced_reports": false}'::jsonb,
    1
),
(
    'pro',
    'حرفه‌ای',
    'مناسب کسب‌وکارهای متوسط — همه ماژول‌ها + سامانه مؤدیان + گزارش‌های پیشرفته',
    30,
    3500000,
    '{"max_users": 10, "max_invoices_per_month": 1000, "treasury": true, "moadiyan": true, "advanced_reports": true}'::jsonb,
    2
),
(
    'enterprise',
    'سازمانی',
    'بدون محدودیت — مناسب شرکت‌های بزرگ + پشتیبانی اختصاصی',
    30,
    8500000,
    '{"max_users": -1, "max_invoices_per_month": -1, "treasury": true, "moadiyan": true, "advanced_reports": true, "priority_support": true}'::jsonb,
    3
);

-- ─────────────────────────────────────────────────────────────────
-- Trigger: وقتی tenant جدید ساخته می‌شود، خودکار subscription با trial
-- ─────────────────────────────────────────────────────────────────
CREATE OR REPLACE FUNCTION create_trial_subscription()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO subscriptions (tenant_id, status, trial_starts_at, trial_ends_at, has_used_trial)
    VALUES (NEW.id, 'trial', NOW(), NOW() + INTERVAL '14 days', TRUE);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_new_tenant_trial
AFTER INSERT ON tenants
FOR EACH ROW
EXECUTE FUNCTION create_trial_subscription();

-- ─────────────────────────────────────────────────────────────────
-- Backfill: ایجاد subscription برای tenantهای موجود
-- ─────────────────────────────────────────────────────────────────
INSERT INTO subscriptions (tenant_id, status, trial_starts_at, trial_ends_at, has_used_trial)
SELECT id, 'trial', NOW(), NOW() + INTERVAL '14 days', TRUE
FROM tenants
WHERE NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.tenant_id = tenants.id);

-- ─────────────────────────────────────────────────────────────────
-- Permissions (سطح owner)
-- ─────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('subscription:read',   'SUBSCRIPTION', 'subscription', 'read',   'مشاهده اشتراک شرکت'),
  ('subscription:buy',    'SUBSCRIPTION', 'subscription', 'buy',    'خرید/تمدید اشتراک'),
  ('subscription:cancel', 'SUBSCRIPTION', 'subscription', 'cancel', 'لغو اشتراک'),
  -- مدیریت کلی سیستم (super admin) — فقط برای نقش‌های سیستمی
  ('admin:plans:manage',    'ADMIN', 'plans',    'manage', 'مدیریت پلن‌های سیستم'),
  ('admin:payments:read',   'ADMIN', 'payments', 'read',   'مشاهده تمام پرداخت‌ها'),
  ('admin:zarinpal:config', 'ADMIN', 'zarinpal', 'config', 'تنظیمات زرین‌پال')
ON CONFLICT (code) DO NOTHING;
