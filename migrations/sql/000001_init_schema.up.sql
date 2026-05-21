BEGIN;

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ── Users ─────────────────────────────────────────────────────────
CREATE TABLE users (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    email         VARCHAR(255) UNIQUE NOT NULL,
    phone         VARCHAR(20)  UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    full_name     VARCHAR(150) NOT NULL,
    avatar_url    TEXT,
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    is_verified   BOOLEAN      NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_users_email ON users(email);

-- ── System Currencies ─────────────────────────────────────────────
CREATE TABLE system_currencies (
    code           VARCHAR(10) PRIMARY KEY,
    name           VARCHAR(100) NOT NULL,
    symbol         VARCHAR(10),
    decimal_places SMALLINT NOT NULL DEFAULT 0
);
INSERT INTO system_currencies VALUES
    ('IRR','ریال ایران','﷼',0), ('IRT','تومان','ت',0),
    ('USD','US Dollar','$',2),  ('EUR','Euro','€',2),
    ('GBP','Pound','£',2),      ('AED','Dirham','د.إ',2),
    ('TRY','Lira','₺',2),       ('CNY','Yuan','¥',2);

-- ── Tenants ───────────────────────────────────────────────────────
CREATE TABLE tenants (
    id          UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id    UUID         NOT NULL REFERENCES users(id),
    name        VARCHAR(200) NOT NULL,
    legal_name  VARCHAR(200),
    national_id VARCHAR(20),
    tax_id      VARCHAR(20),
    logo_url    TEXT,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_tenants_owner ON tenants(owner_id);

-- ── Tenant Settings ───────────────────────────────────────────────
CREATE TABLE tenant_settings (
    tenant_id          UUID        PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    base_currency_code VARCHAR(10) NOT NULL DEFAULT 'IRR' REFERENCES system_currencies(code),
    fiscal_year_start  SMALLINT    NOT NULL DEFAULT 1 CHECK(fiscal_year_start BETWEEN 1 AND 12),
    date_format        VARCHAR(20) NOT NULL DEFAULT 'jalali' CHECK(date_format IN ('jalali','gregorian')),
    language           VARCHAR(10) NOT NULL DEFAULT 'fa' CHECK(language IN ('fa','en')),
    timezone           VARCHAR(50) NOT NULL DEFAULT 'Asia/Tehran',
    decimal_places     SMALLINT    NOT NULL DEFAULT 0 CHECK(decimal_places BETWEEN 0 AND 4),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Tenant Currencies ─────────────────────────────────────────────
CREATE TABLE tenant_currencies (
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    currency_code VARCHAR(10) NOT NULL REFERENCES system_currencies(code),
    is_base       BOOLEAN     NOT NULL DEFAULT FALSE,
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    PRIMARY KEY (tenant_id, currency_code)
);
CREATE UNIQUE INDEX idx_tenant_one_base_currency ON tenant_currencies(tenant_id) WHERE is_base=TRUE;

CREATE TABLE IF NOT EXISTS fiscal_years (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name            VARCHAR(50) NOT NULL,        -- '۱۴۰۲'، 'سال مالی ۱۴۰۲'
    start_date      DATE NOT NULL,
    end_date        DATE NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'open',  -- open | closing | closed | archived
    closed_at       TIMESTAMPTZ,
    closed_by       UUID REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, name),
    CHECK (start_date < end_date),
    CHECK (status IN ('open', 'closing', 'closed', 'archived'))
);
CREATE INDEX IF NOT EXISTS idx_fiscal_years_tenant ON fiscal_years(tenant_id);
CREATE INDEX IF NOT EXISTS idx_fiscal_years_active ON fiscal_years(tenant_id) WHERE status = 'open';


-- ── Modules ───────────────────────────────────────────────────────
CREATE TABLE modules (
    code        VARCHAR(20)  PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    description TEXT,
    sort_order  SMALLINT     NOT NULL DEFAULT 0,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE
);
INSERT INTO modules VALUES
    ('ACC','حسابداری',      'ثبت اسناد، دفتر کل، گزارشات',     1, TRUE),
    ('INV','انبارداری',     'کالا، رسید و حواله انبار',         2, TRUE),
    ('SAL','فروش',          'فاکتور، مشتریان، وصول',            3, TRUE),
    ('PRD','تولید',         'دستور تولید، مواد اولیه',          4, TRUE),
    ('PAY','حقوق و دستمزد','حقوق کارکنان، بیمه',               5, TRUE),
    ('CSH','صندوق و بانک',  'دریافت، پرداخت، مغایرت بانکی',    6, TRUE);

-- ── Plans & Subscriptions ─────────────────────────────────────────
CREATE TABLE plans (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(100) NOT NULL,
    description TEXT,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE plan_modules (
    plan_id        UUID          NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    module_code    VARCHAR(20)   NOT NULL REFERENCES modules(code),
    yearly_price   NUMERIC(15,2) NOT NULL CHECK(yearly_price >= 0),
    lifetime_price NUMERIC(15,2)          CHECK(lifetime_price >= 0),
    PRIMARY KEY (plan_id, module_code)
);
CREATE TABLE tenant_subscriptions (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    module_code  VARCHAR(20) NOT NULL REFERENCES modules(code),
    billing_type VARCHAR(20) NOT NULL CHECK(billing_type IN ('yearly','lifetime')),
    started_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at   TIMESTAMPTZ,
    is_active    BOOLEAN     NOT NULL DEFAULT TRUE,
    price_paid   NUMERIC(15,2),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_subscriptions_active ON tenant_subscriptions(tenant_id, module_code) WHERE is_active=TRUE;

-- ── Tenant Users ──────────────────────────────────────────────────
CREATE TABLE tenant_users (
    id        UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id   UUID        NOT NULL REFERENCES users(id)   ON DELETE CASCADE,
    is_owner  BOOLEAN     NOT NULL DEFAULT FALSE,
    is_active BOOLEAN     NOT NULL DEFAULT TRUE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, user_id)
);
CREATE INDEX idx_tenant_users_user ON tenant_users(user_id);

-- ── RBAC ──────────────────────────────────────────────────────────
CREATE TABLE permissions (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(100) UNIQUE NOT NULL,
    module_code VARCHAR(20) REFERENCES modules(code),
    resource    VARCHAR(50) NOT NULL,
    action      VARCHAR(50) NOT NULL,
    description TEXT
);
INSERT INTO permissions(code,module_code,resource,action,description) VALUES
    ('acc:account:read',    'ACC','account','read',   'مشاهده حساب‌ها'),
    ('acc:account:create',  'ACC','account','create', 'ایجاد حساب'),
    ('acc:account:update',  'ACC','account','update', 'ویرایش حساب'),
    ('acc:account:delete',  'ACC','account','delete', 'حذف حساب'),
    ('acc:journal:read',    'ACC','journal','read',   'مشاهده اسناد'),
    ('acc:journal:create',  'ACC','journal','create', 'ثبت سند'),
    ('acc:journal:update',  'ACC','journal','update', 'ویرایش سند'),
    ('acc:journal:delete',  'ACC','journal','delete', 'حذف سند'),
    ('acc:journal:approve', 'ACC','journal','approve','تایید سند'),
    ('acc:report:view',     'ACC','report', 'view',   'مشاهده گزارش'),
    ('acc:report:export',   'ACC','report', 'export', 'خروجی گزارش'),
    ('inv:product:read',    'INV','product','read',   'مشاهده کالا'),
    ('inv:product:create',  'INV','product','create', 'ایجاد کالا'),
    ('inv:product:update',  'INV','product','update', 'ویرایش کالا'),
    ('inv:product:delete',  'INV','product','delete', 'حذف کالا'),
    ('inv:receipt:create',  'INV','receipt','create', 'رسید انبار'),
    ('inv:receipt:approve', 'INV','receipt','approve','تایید رسید'),
    ('inv:issue:create',    'INV','issue',  'create', 'حواله انبار'),
    ('inv:issue:approve',   'INV','issue',  'approve','تایید حواله'),
    ('inv:report:view',     'INV','report', 'view',   'گزارش انبار'),
    ('sal:customer:read',   'SAL','customer','read',  'مشاهده مشتریان'),
    ('sal:customer:create', 'SAL','customer','create','ایجاد مشتری'),
    ('sal:invoice:read',    'SAL','invoice','read',   'مشاهده فاکتور'),
    ('sal:invoice:create',  'SAL','invoice','create', 'صدور فاکتور'),
    ('sal:invoice:update',  'SAL','invoice','update', 'ویرایش فاکتور'),
    ('sal:invoice:delete',  'SAL','invoice','delete', 'حذف فاکتور'),
    ('sal:invoice:approve', 'SAL','invoice','approve','تایید فاکتور'),
    ('sal:report:view',     'SAL','report', 'view',   'گزارش فروش'),
    ('prd:bom:read',        'PRD','bom',    'read',   'مشاهده BOM'),
    ('prd:bom:create',      'PRD','bom',    'create', 'ایجاد BOM'),
    ('prd:order:create',    'PRD','order',  'create', 'دستور تولید'),
    ('prd:order:approve',   'PRD','order',  'approve','تایید تولید'),
    ('prd:report:view',     'PRD','report', 'view',   'گزارش تولید'),
    ('pay:employee:read',   'PAY','employee','read',  'مشاهده کارکنان'),
    ('pay:employee:create', 'PAY','employee','create','ایجاد کارمند'),
    ('pay:employee:update', 'PAY','employee','update','ویرایش کارمند'),
    ('pay:payroll:calc',    'PAY','payroll','calculate','محاسبه حقوق'),
    ('pay:payroll:approve', 'PAY','payroll','approve','تایید حقوق'),
    ('pay:report:view',     'PAY','report', 'view',   'گزارش حقوق'),
    ('csh:receipt:create',  'CSH','receipt','create', 'دریافت وجه'),
    ('csh:payment:create',  'CSH','payment','create', 'پرداخت وجه'),
    ('csh:bank:reconcile',  'CSH','bank',  'reconcile','مغایرت بانکی'),
    ('csh:report:view',     'CSH','report', 'view',   'گزارش صندوق');

CREATE TABLE roles (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        REFERENCES tenants(id) ON DELETE CASCADE,
    name        VARCHAR(100) NOT NULL,
    description TEXT,
    is_system   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_roles_tenant ON roles(tenant_id);

CREATE TABLE role_permissions (
    role_id       UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY(role_id, permission_id)
);
CREATE TABLE user_roles (
    tenant_user_id UUID NOT NULL REFERENCES tenant_users(id) ON DELETE CASCADE,
    role_id        UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY(tenant_user_id, role_id)
);
CREATE TABLE user_permissions (
    tenant_user_id UUID    NOT NULL REFERENCES tenant_users(id) ON DELETE CASCADE,
    permission_id  UUID    NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    granted        BOOLEAN NOT NULL,
    PRIMARY KEY(tenant_user_id, permission_id)
);

-- ── Audit Log ─────────────────────────────────────────────────────
CREATE TABLE audit_logs (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID        REFERENCES tenants(id),
    user_id        UUID        REFERENCES users(id),
    fiscal_year_id UUID        REFERENCES fiscal_years(id),
    action         VARCHAR(100) NOT NULL,
    resource       VARCHAR(100) NOT NULL,
    resource_id    UUID,
    old_data       JSONB,
    new_data       JSONB,
    ip_address     INET,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_tenant ON audit_logs(tenant_id, created_at DESC);
CREATE INDEX idx_audit_resource ON audit_logs(resource, resource_id);

COMMIT;
