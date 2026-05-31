-- ════════════════════════════════════════════════════════════════════
-- Migration 000032: Budgeting & Budget Control
-- — بودجه per account (ساده، بدون نیاز به dimension)
-- — منطقی برای variance reports
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) جدول account_budgets — بودجه ساده per account
-- ──────────────────────────────────────────────────────────────────
-- این جدول برای حساب‌هایی است که نیاز به تفکیک بر اساس dimension ندارند
-- مثلاً: «بودجه کل هزینه آب و برق در سال ۱۴۰۴ = ۲۰۰ میلیون»
CREATE TABLE IF NOT EXISTS account_budgets (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id    UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    account_id        UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE CASCADE,

    -- بودجه سالانه
    annual_budget     DECIMAL(20, 4) NOT NULL DEFAULT 0,
    -- توزیع ماهانه (۱۲ مقدار) — اگر خالی، تقسیم مساوی فرض می‌شود
    monthly_budget    JSONB NOT NULL DEFAULT '[]',  -- ["100","100",...,"100"]

    -- نوع بودجه: hard = اجباری (هشدار در صورت تجاوز)، soft = راهنمایی
    budget_type       TEXT NOT NULL DEFAULT 'soft' CHECK (budget_type IN ('soft', 'hard')),
    notes             TEXT,

    -- audit
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, fiscal_year_id, account_id),
    CHECK (annual_budget >= 0)
);

CREATE INDEX IF NOT EXISTS idx_account_budgets_lookup
  ON account_budgets(tenant_id, fiscal_year_id, account_id);
CREATE INDEX IF NOT EXISTS idx_account_budgets_fy
  ON account_budgets(tenant_id, fiscal_year_id);

COMMENT ON TABLE account_budgets IS
  'بودجه per (سرفصل، سال مالی) — برای کنترل و variance analysis';
COMMENT ON COLUMN account_budgets.budget_type IS
  'soft = راهنمایی (فقط هشدار), hard = اجباری (می‌توان مسدود کرد در آینده)';

-- ──────────────────────────────────────────────────────────────────
-- ۲) View کاربردی: تجمیع actual per account/fy/month
-- ──────────────────────────────────────────────────────────────────
-- این view برای variance reports استفاده می‌شود
-- توجه: actual بر مبنای revenue/expense محاسبه می‌شود
--   - revenue: credit - debit (مثبت = درآمد محقق‌شده)
--   - expense: debit - credit (مثبت = هزینه واقعی)
CREATE OR REPLACE VIEW v_account_actuals AS
SELECT
    je.tenant_id,
    je.fiscal_year_id,
    a.id AS account_id,
    a.code AS account_code,
    a.name AS account_name,
    a.account_type,
    EXTRACT(MONTH FROM je.entry_date)::INT AS month_no,
    SUM(jl.debit) AS total_debit,
    SUM(jl.credit) AS total_credit,
    CASE
        WHEN a.account_type = 'revenue' THEN SUM(jl.credit) - SUM(jl.debit)
        WHEN a.account_type = 'expense' THEN SUM(jl.debit) - SUM(jl.credit)
        ELSE SUM(jl.debit) - SUM(jl.credit)
    END AS actual_amount
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
JOIN ledger_accounts a ON a.id = jl.account_id
WHERE je.status = 'final'
  AND je.deleted_at IS NULL
GROUP BY je.tenant_id, je.fiscal_year_id, a.id, a.code, a.name, a.account_type, EXTRACT(MONTH FROM je.entry_date);

COMMENT ON VIEW v_account_actuals IS
  'تجمیع actual per (account, month) — برای variance reports';

-- ──────────────────────────────────────────────────────────────────
-- ۳) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:budget:read',    'ACC', 'budget', 'read',    'مشاهده بودجه‌ها'),
  ('acc:budget:manage',  'ACC', 'budget', 'manage',  'مدیریت بودجه‌ها'),
  ('acc:budget:variance','ACC', 'budget', 'variance','مشاهده گزارش انحراف بودجه')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN ('acc:budget:read', 'acc:budget:manage', 'acc:budget:variance')
ON CONFLICT DO NOTHING;
