BEGIN;

-- ── انواع تفصیلی (dimension types) ──────────────────────────────
-- هر شرکت می‌تواند انواع دلخواه تفصیلی تعریف کند: مشتری، تامین‌کننده،
-- مرکز هزینه، پروژه، پرسنل، ...
-- انواع پیش‌فرض هنگام ایجاد tenant اضافه می‌شوند.
CREATE TABLE dimension_types (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code            VARCHAR(30) NOT NULL,        -- 'customer', 'supplier', 'cost_center', 'project'
    name            VARCHAR(100) NOT NULL,       -- نمایشی: 'مشتری'، 'مرکز هزینه'
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,  -- نوع پیش‌فرض، قابل حذف نیست
    sort_order      INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, code)
);
CREATE INDEX idx_dimension_types_tenant ON dimension_types(tenant_id);

-- ── تفصیلی شناور (floating subsidiaries) ────────────────────────
-- لیست‌های مستقل از سرفصل‌ها — مثل لیست مشتریان، لیست پروژه‌ها
-- هر مورد یک code یکتا در نوع خودش دارد
CREATE TABLE floating_subs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    dimension_type_id UUID NOT NULL REFERENCES dimension_types(id) ON DELETE RESTRICT,
    code            VARCHAR(50) NOT NULL,        -- کد منحصر به‌فرد در نوع: 'C001'
    name            VARCHAR(255) NOT NULL,       -- نام: 'علی محمدی'
    description     TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    metadata        JSONB NOT NULL DEFAULT '{}',  -- فیلدهای اضافی (تلفن، آدرس، ...)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, dimension_type_id, code)
);
CREATE INDEX idx_floating_subs_tenant_type ON floating_subs(tenant_id, dimension_type_id);
CREATE INDEX idx_floating_subs_active ON floating_subs(tenant_id) WHERE is_active = true;
CREATE INDEX idx_floating_subs_search ON floating_subs(tenant_id, name);

-- ── سرفصل‌های حسابداری (chart of accounts) ──────────────────────
-- ساختار درختی نامحدود با parent_id
-- account_type: نوع حسابی — تعیین می‌کند در کدام صورت مالی نمایش یابد
-- nature: ماهیت طبیعی — debit (دارایی/هزینه) یا credit (بدهی/سرمایه/درآمد)
-- level: عمق در درخت (0=ریشه، 1، 2، ...) — برای گزارش‌گیری سریع
CREATE TYPE account_type_enum AS ENUM (
    'asset',        -- دارایی
    'liability',    -- بدهی
    'equity',       -- حقوق صاحبان سهام
    'revenue',      -- درآمد
    'expense',      -- هزینه
    'contra_asset', -- کاهنده دارایی (مثل استهلاک انباشته)
    'contra_revenue' -- کاهنده درآمد (مثل برگشت از فروش)
);

CREATE TYPE account_nature_enum AS ENUM ('debit', 'credit');

CREATE TABLE ledger_accounts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    parent_id       UUID REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    code            VARCHAR(30) NOT NULL,
    name            VARCHAR(255) NOT NULL,
    description     TEXT,
    account_type    account_type_enum NOT NULL,
    nature          account_nature_enum NOT NULL,
    level           INT NOT NULL DEFAULT 0,      -- 0 برای ریشه
    path            TEXT NOT NULL,               -- 'parent_code/child_code/grandchild_code' — مفید برای گزارش
    is_postable     BOOLEAN NOT NULL DEFAULT FALSE,  -- آیا می‌توان مستقیماً سند زد؟ (فقط برگ‌ها معمولاً)
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,  -- پیش‌فرض، غیرقابل حذف
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    -- ابعاد تفصیلی الزامی (مثلاً برای 1011 صندوق، اجباری: ندارد)
    -- (مثلاً برای بدهکاران تجاری، اجباری: customer)
    required_dimensions JSONB NOT NULL DEFAULT '[]',  -- ['customer'] یا []
    -- ابعاد تفصیلی مجاز (اگر خالی، همه مجازاند)
    allowed_dimensions  JSONB NOT NULL DEFAULT '[]',
    -- ارز پایه‌ی این حساب — مثلاً «صندوق دلار» همیشه USD است
    currency_code   VARCHAR(3) NOT NULL DEFAULT 'IRR',
    -- متادیتای دلخواه
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, code),
    -- منع چرخه‌ی parent
    CONSTRAINT chk_no_self_parent CHECK (id != parent_id)
);
CREATE INDEX idx_accounts_tenant ON ledger_accounts(tenant_id);
CREATE INDEX idx_accounts_parent ON ledger_accounts(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_accounts_path ON ledger_accounts(tenant_id, path);
CREATE INDEX idx_accounts_postable ON ledger_accounts(tenant_id) WHERE is_postable = true AND is_active = true;
CREATE INDEX idx_accounts_type ON ledger_accounts(tenant_id, account_type);

-- ── ارزها ─────────────────────────────────────────────────────────
CREATE TABLE currencies (
    code            VARCHAR(3) PRIMARY KEY,         -- 'IRR', 'USD', 'EUR'
    name            VARCHAR(100) NOT NULL,          -- 'ریال ایران'
    symbol          VARCHAR(10) NOT NULL DEFAULT '',
    decimal_places  INT NOT NULL DEFAULT 0,         -- ریال = 0، USD = 2
    is_active       BOOLEAN NOT NULL DEFAULT TRUE
);

INSERT INTO currencies (code, name, symbol, decimal_places) VALUES
    ('IRR', 'ریال ایران', 'ریال', 0),
    ('USD', 'دلار آمریکا', '$', 2),
    ('EUR', 'یورو', '€', 2),
    ('AED', 'درهم امارات', 'د.إ', 2),
    ('TRY', 'لیر ترکیه', '₺', 2),
    ('CNY', 'یوان چین', '¥', 2),
    ('GBP', 'پوند', '£', 2);

-- نرخ ارز در روزهای مختلف — برای محاسبات
CREATE TABLE exchange_rates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    from_currency   VARCHAR(3) NOT NULL REFERENCES currencies(code),
    to_currency     VARCHAR(3) NOT NULL REFERENCES currencies(code),
    rate            NUMERIC(28, 8) NOT NULL CHECK (rate > 0),
    rate_date       DATE NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, from_currency, to_currency, rate_date)
);
CREATE INDEX idx_rates_lookup ON exchange_rates(tenant_id, from_currency, to_currency, rate_date DESC);

COMMIT;
