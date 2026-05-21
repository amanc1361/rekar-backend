BEGIN;

-- ── مانده حساب‌ها (account balances - subledger) ─────────────────
-- aggregate شده — سرعت‌بخشی به گزارش‌ها
-- بعد از هر POST/UPDATE/VOID سند به‌روز می‌شود
-- نگه‌دارنده‌ی opening + period + closing برای هر (account, dimensions, period)
CREATE TABLE account_balances (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id     UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    account_id         UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE CASCADE,
    -- ترکیب تفصیلی به صورت hash deterministic — می‌تواند خالی باشد
    -- مثلاً: hash('customer:abc123|cost_center:def456')
    dimension_signature VARCHAR(64) NOT NULL DEFAULT '',
    -- jsonb واقعی برای lookup: {"customer":"abc123","cost_center":"def456"}
    dimensions         JSONB NOT NULL DEFAULT '{}',
    -- دوره: ماه شمسی یا میلادی به صورت 'YYYY-MM'
    period             VARCHAR(7) NOT NULL,            -- '1402-12'
    -- مانده‌ها (به ارز پایه)
    opening_debit      NUMERIC(28, 4) NOT NULL DEFAULT 0,
    opening_credit     NUMERIC(28, 4) NOT NULL DEFAULT 0,
    period_debit       NUMERIC(28, 4) NOT NULL DEFAULT 0,
    period_credit      NUMERIC(28, 4) NOT NULL DEFAULT 0,
    closing_debit      NUMERIC(28, 4) GENERATED ALWAYS AS (opening_debit + period_debit) STORED,
    closing_credit     NUMERIC(28, 4) GENERATED ALWAYS AS (opening_credit + period_credit) STORED,
    last_updated       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, fiscal_year_id, account_id, dimension_signature, period)
);
CREATE INDEX idx_balances_account_period ON account_balances(tenant_id, account_id, period);
CREATE INDEX idx_balances_year_period ON account_balances(tenant_id, fiscal_year_id, period);

-- ── قوانین پست خودکار (posting rules) ───────────────────────────
-- برای ماژول‌های آینده (انبار، فروش، صندوق، ...) — هر event یک سند می‌سازد
-- در فاز ۴ کامل می‌شود، فعلاً ساختار آماده می‌کنیم
CREATE TABLE posting_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    event_type      VARCHAR(100) NOT NULL,    -- 'sales.invoice_issued', 'inventory.receipt'
    name            VARCHAR(255) NOT NULL,    -- 'فروش نقدی'
    description     TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    priority        INT NOT NULL DEFAULT 0,   -- ترتیب اعمال در صورت چند rule
    -- شرایط اعمال (filter روی payload event)
    -- [{"field":"payment_method","op":"eq","value":"cash"}]
    conditions      JSONB NOT NULL DEFAULT '[]',
    -- نحوه ساخت سند
    -- [{"side":"debit","account_code":"1011","amount_field":"total"},
    --  {"side":"credit","account_resolver":"tafsili_lookup","tafsili_type":"customer","tafsili_field":"customer_id","amount_field":"total"}]
    postings        JSONB NOT NULL,
    -- توضیح پیش‌فرض سند
    description_template TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID NOT NULL REFERENCES users(id),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, event_type, name)
);
CREATE INDEX idx_posting_rules_event ON posting_rules(tenant_id, event_type) WHERE is_active = true;

-- ── قفل دوره‌ها (period locking) ─────────────────────────────────
-- بعد از بستن یک دوره، نمی‌توان سند برای آن دوره ثبت یا ویرایش کرد
CREATE TABLE period_locks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id  UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    period          VARCHAR(7) NOT NULL,        -- '1402-12'
    locked_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_by       UUID NOT NULL REFERENCES users(id),
    reason          TEXT,
    UNIQUE(tenant_id, fiscal_year_id, period)
);
CREATE INDEX idx_period_locks ON period_locks(tenant_id, fiscal_year_id, period);

-- ── Audit Log ─────────────────────────────────────────────────────
-- ذخیره‌ی همه تغییرات روی سرفصل‌ها و اسناد
-- entity_type: 'account' | 'journal_entry' | 'floating_sub' | 'fiscal_year'
-- action: 'create' | 'update' | 'delete' | 'post' | 'void' | 'reverse'
CREATE TABLE accounting_audit_log (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    entity_type     VARCHAR(50) NOT NULL,
    entity_id       UUID NOT NULL,
    action          VARCHAR(30) NOT NULL,
    user_id         UUID NOT NULL REFERENCES users(id),
    -- snapshot قبل و بعد (برای امکان revert اگر لازم شد)
    before_data     JSONB,
    after_data      JSONB,
    -- توضیح
    note            TEXT,
    -- IP و user-agent برای forensics
    ip_address      INET,
    user_agent      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_entity ON accounting_audit_log(tenant_id, entity_type, entity_id);
CREATE INDEX idx_audit_user ON accounting_audit_log(tenant_id, user_id);
CREATE INDEX idx_audit_date ON accounting_audit_log(tenant_id, created_at DESC);
CREATE INDEX idx_audit_action ON accounting_audit_log(tenant_id, action);

COMMIT;
