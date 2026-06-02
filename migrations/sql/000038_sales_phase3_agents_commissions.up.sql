-- ════════════════════════════════════════════════════════════════════
-- Migration 000038: Sales Phase 3 — Sales Agents & Commissions
--
-- این فاز شامل ۵ بخش است:
--   ۱) sales_agents: ویزیتور، فروشنده، بازاریاب
--   ۲) commission_rules: override defaults per محصول/دسته/مشتری
--   ۳) commissions: کمیسیون محاسبه‌شده per فاکتور (با split)
--   ۴) marketer_attributions: معرفی مشتری توسط بازاریاب
--   ۵) visit_logs: ردیابی فعالیت ویزیتور
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) Sales Agents
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS sales_agents (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id                  UUID REFERENCES users(id) ON DELETE SET NULL,  -- اختیاری

    code                     VARCHAR(50) NOT NULL,
    full_name                VARCHAR(200) NOT NULL,
    national_code            VARCHAR(20),
    phone                    VARCHAR(50),
    email                    VARCHAR(100),
    address                  TEXT,

    -- نوع agent
    agent_type               TEXT NOT NULL
        CHECK (agent_type IN ('sales_rep', 'visitor', 'marketer')),

    -- مخصوص ویزیتور
    territory                TEXT,            -- منطقه فعالیت
    can_issue_invoices       BOOLEAN NOT NULL DEFAULT FALSE,  -- آیا ویزیتور خود می‌تواند فاکتور صادر کند؟
    visit_allowance_per_day  DECIMAL(20, 4),  -- پایه روزانه ویزیت

    -- تنظیمات پیش‌فرض کمیسیون
    default_commission_type   TEXT
        CHECK (default_commission_type IN ('percentage', 'fixed', 'mixed', NULL)),
    default_commission_rate   DECIMAL(10, 4),  -- درصد (0-100)
    default_fixed_per_invoice DECIMAL(20, 4),  -- مبلغ ثابت per فاکتور
    default_commission_base   TEXT
        CHECK (default_commission_base IN ('gross', 'net', 'collected', NULL)),
    -- gross: قبل از تخفیف
    -- net:   پس از تخفیف، قبل از مالیات
    -- collected: فقط پس از وصول پول (برای فروش اعتباری)

    -- مخصوص بازاریاب
    marketer_validity_months INT,  -- مثلاً ۶ ماه از تاریخ معرفی مشتری

    status                   TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'inactive')),
    hire_date                DATE,
    notes                    TEXT,

    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, code)
);

CREATE INDEX IF NOT EXISTS idx_sales_agents_tenant
    ON sales_agents(tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_sales_agents_type
    ON sales_agents(tenant_id, agent_type) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_sales_agents_user
    ON sales_agents(user_id) WHERE user_id IS NOT NULL;

COMMENT ON TABLE sales_agents IS
    'فروشنده، ویزیتور و بازاریاب — هر فاکتور می‌تواند یک یا چند agent با split کمیسیون داشته باشد';
COMMENT ON COLUMN sales_agents.can_issue_invoices IS
    'برای ویزیتور: آیا اجازه صدور مستقیم فاکتور دارد یا فقط سفارش می‌گیرد؟';
COMMENT ON COLUMN sales_agents.default_commission_base IS
    'پایه محاسبه: gross (قبل از تخفیف)، net (پس از تخفیف، قبل از مالیات)، collected (پس از وصول)';

-- ──────────────────────────────────────────────────────────────────
-- ۲) Commission Rules — override defaults
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS commission_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id        UUID NOT NULL REFERENCES sales_agents(id) ON DELETE CASCADE,

    -- scope: روی چه چیزی این قاعده اعمال می‌شود
    scope           TEXT NOT NULL
        CHECK (scope IN ('all', 'category', 'product', 'customer')),
    scope_id        UUID,  -- nullable برای scope='all'

    -- override settings
    commission_type TEXT NOT NULL
        CHECK (commission_type IN ('percentage', 'fixed', 'mixed')),
    rate            DECIMAL(10, 4),
    fixed_amount    DECIMAL(20, 4),
    base            TEXT NOT NULL DEFAULT 'net'
        CHECK (base IN ('gross', 'net', 'collected')),

    -- اولویت: عدد بزرگ‌تر = اولویت بالاتر (روی default غلبه می‌کند)
    priority        INT NOT NULL DEFAULT 0,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,

    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- یک agent نمی‌تواند دو قاعده با همان scope/scope_id داشته باشد
    UNIQUE(tenant_id, agent_id, scope, scope_id)
);

CREATE INDEX IF NOT EXISTS idx_commission_rules_agent
    ON commission_rules(agent_id, is_active);
CREATE INDEX IF NOT EXISTS idx_commission_rules_scope
    ON commission_rules(tenant_id, scope, scope_id) WHERE is_active = TRUE;

COMMENT ON TABLE commission_rules IS
    'قواعد override برای کمیسیون per محصول/دسته/مشتری per agent';

-- ──────────────────────────────────────────────────────────────────
-- ۳) Commissions — کمیسیون محاسبه‌شده per فاکتور
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS commissions (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id                 UUID NOT NULL REFERENCES sales_agents(id) ON DELETE RESTRICT,
    sales_document_id        UUID NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,

    -- snapshot (در صورت تغییر agent بعداً، فاکتور قدیمی همان مقادیر را نشان دهد)
    agent_type_snapshot      TEXT NOT NULL,
    agent_code_snapshot      VARCHAR(50),
    agent_name_snapshot      VARCHAR(200),

    -- محاسبه
    base_amount              DECIMAL(20, 4) NOT NULL,  -- مبلغ فاکتور که commission روی آن محاسبه شده
    share_percent            DECIMAL(10, 4) NOT NULL DEFAULT 100,  -- در صورت split (مجموع چند agent باید =100)
    commission_type          TEXT NOT NULL
        CHECK (commission_type IN ('percentage', 'fixed', 'mixed')),
    rate                     DECIMAL(10, 4),
    fixed_amount             DECIMAL(20, 4),
    calculated_amount        DECIMAL(20, 4) NOT NULL,

    -- وضعیت
    status                   TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'paid', 'cancelled')),
    -- pending: فاکتور تأیید شده ولی هنوز پول مشتری وصول نشده
    -- approved: پول وصول شده، آماده پرداخت
    -- paid: پرداخت شد به agent
    -- cancelled: فاکتور void شد یا کمیسیون لغو شد

    -- زمان‌بندی
    approved_at              TIMESTAMPTZ,
    approved_by              UUID REFERENCES users(id) ON DELETE SET NULL,
    paid_at                  TIMESTAMPTZ,
    paid_by                  UUID REFERENCES users(id) ON DELETE SET NULL,
    payment_journal_id       UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    notes                    TEXT,

    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_commissions_agent
    ON commissions(tenant_id, agent_id, status);
CREATE INDEX IF NOT EXISTS idx_commissions_doc
    ON commissions(sales_document_id);
CREATE INDEX IF NOT EXISTS idx_commissions_status
    ON commissions(tenant_id, status, created_at DESC);

COMMENT ON TABLE commissions IS
    'کمیسیون محاسبه‌شده per (فاکتور × agent) — یک فاکتور می‌تواند چند رکورد commission داشته باشد (split)';

-- ──────────────────────────────────────────────────────────────────
-- ۴) Marketer Attributions — معرفی مشتری توسط بازاریاب
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS marketer_attributions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    marketer_agent_id   UUID NOT NULL REFERENCES sales_agents(id) ON DELETE CASCADE,
    customer_id         UUID NOT NULL REFERENCES floating_subs(id) ON DELETE CASCADE,

    attributed_at       DATE NOT NULL,  -- تاریخ معرفی
    valid_until         DATE NOT NULL,  -- بر اساس agent.marketer_validity_months

    status              TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'expired', 'revoked')),
    notes               TEXT,

    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID REFERENCES users(id) ON DELETE SET NULL,

    -- یک مشتری می‌تواند فقط توسط یک بازاریاب در هر بازه‌ی فعال معرفی شود
    UNIQUE(tenant_id, customer_id, marketer_agent_id)
);

CREATE INDEX IF NOT EXISTS idx_attributions_customer
    ON marketer_attributions(tenant_id, customer_id, status);
CREATE INDEX IF NOT EXISTS idx_attributions_active
    ON marketer_attributions(tenant_id, valid_until)
    WHERE status = 'active';

COMMENT ON TABLE marketer_attributions IS
    'ثبت معرفی مشتری توسط بازاریاب — برای محاسبه کمیسیون lifetime در دوره اعتبار';

-- ──────────────────────────────────────────────────────────────────
-- ۵) Visit Logs — ردیابی فعالیت ویزیتور
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS visit_logs (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id              UUID NOT NULL REFERENCES sales_agents(id) ON DELETE CASCADE,
    customer_id           UUID NOT NULL REFERENCES floating_subs(id) ON DELETE CASCADE,

    visit_date            DATE NOT NULL,
    visit_time            TIME,
    duration_minutes      INT,

    outcome               TEXT NOT NULL
        CHECK (outcome IN ('order_placed', 'no_order', 'not_present', 'rescheduled', 'cancelled')),
    related_sales_doc_id  UUID REFERENCES sales_documents(id) ON DELETE SET NULL,

    notes                 TEXT,
    location_address      TEXT,  -- آدرس واقعی ویزیت

    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by            UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_visit_logs_agent_date
    ON visit_logs(tenant_id, agent_id, visit_date DESC);
CREATE INDEX IF NOT EXISTS idx_visit_logs_customer
    ON visit_logs(tenant_id, customer_id, visit_date DESC);

COMMENT ON TABLE visit_logs IS
    'گزارش ویزیت‌های ویزیتورها — برای ارزیابی عملکرد و فعالیت';

-- ──────────────────────────────────────────────────────────────────
-- ۶) اضافه‌کردن agent reference به sales_documents
-- ──────────────────────────────────────────────────────────────────
-- توجه: این primary agent است؛ برای split از جدول commissions استفاده می‌شود.
ALTER TABLE sales_documents
    ADD COLUMN IF NOT EXISTS sales_agent_id UUID REFERENCES sales_agents(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS agent_role_snapshot TEXT;

CREATE INDEX IF NOT EXISTS idx_sales_documents_agent
    ON sales_documents(tenant_id, sales_agent_id)
    WHERE sales_agent_id IS NOT NULL;

-- ──────────────────────────────────────────────────────────────────
-- ۷) تنظیمات tenant — حساب پیش‌فرض "کمیسیون قابل پرداخت" و "هزینه کمیسیون"
-- ──────────────────────────────────────────────────────────────────
ALTER TABLE sales_settings
    ADD COLUMN IF NOT EXISTS commission_expense_account_id UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS commission_payable_account_id UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL;

COMMENT ON COLUMN sales_settings.commission_expense_account_id IS
    'حساب "هزینه کمیسیون فروش" (debit هنگام approve commission)';
COMMENT ON COLUMN sales_settings.commission_payable_account_id IS
    'حساب "کمیسیون قابل پرداخت" (credit هنگام approve، debit هنگام payout)';

-- ──────────────────────────────────────────────────────────────────
-- ۸) Permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('sales:agent:read',        'SALES', 'agent',        'read',    'مشاهده agents فروش'),
    ('sales:agent:manage',      'SALES', 'agent',        'manage',  'مدیریت agents فروش'),
    ('sales:commission:read',   'SALES', 'commission',   'read',    'مشاهده کمیسیون‌ها'),
    ('sales:commission:manage', 'SALES', 'commission',   'manage',  'مدیریت کمیسیون‌ها (تأیید، لغو)'),
    ('sales:commission:pay',    'SALES', 'commission',   'pay',     'پرداخت کمیسیون'),
    ('sales:visit:read',        'SALES', 'visit',        'read',    'مشاهده گزارش ویزیت'),
    ('sales:visit:manage',      'SALES', 'visit',        'manage',  'ثبت گزارش ویزیت')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'sales:agent:read', 'sales:agent:manage',
    'sales:commission:read', 'sales:commission:manage', 'sales:commission:pay',
    'sales:visit:read', 'sales:visit:manage'
  )
ON CONFLICT DO NOTHING;
