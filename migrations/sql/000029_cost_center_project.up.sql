-- ════════════════════════════════════════════════════════════════════
-- Migration 000029: Cost Center + Project Enhancements
-- — افزودن سلسله‌مراتب به floating_subs (برای مراکز هزینه چندسطحی)
-- — افزودن فیلدهای اختصاصی پروژه (تاریخ شروع/پایان، وضعیت، مدیر)
-- — افزودن required_dimensions به ledger_accounts (اجباری بودن بُعد)
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) سلسله‌مراتب در floating_subs
-- ──────────────────────────────────────────────────────────────────
-- هر تفصیلی می‌تواند parent داشته باشد (برای مراکز هزینه: شعبه → بخش → تیم)
ALTER TABLE floating_subs
  ADD COLUMN IF NOT EXISTS parent_id UUID REFERENCES floating_subs(id) ON DELETE RESTRICT,
  ADD COLUMN IF NOT EXISTS level INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS path TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_floating_subs_parent ON floating_subs(parent_id)
  WHERE parent_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_floating_subs_path ON floating_subs(tenant_id, path);

-- اولین مقداردهی path = code برای رکوردهای موجود
UPDATE floating_subs SET path = code WHERE path = '';

COMMENT ON COLUMN floating_subs.parent_id IS
  'تفصیلی والد برای ساختار درختی (مثلاً: شعبه تهران → بخش فروش → تیم B2B)';
COMMENT ON COLUMN floating_subs.path IS
  'مسیر کامل از ریشه — برای queryهای descendant سریع';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول اختصاصی برای پروژه‌ها (extension روی floating_subs)
-- ──────────────────────────────────────────────────────────────────
-- وقتی floating_sub از نوع 'project' است، اطلاعات تخصصی پروژه را اینجا نگه می‌داریم
CREATE TABLE IF NOT EXISTS project_details (
    floating_sub_id   UUID PRIMARY KEY REFERENCES floating_subs(id) ON DELETE CASCADE,
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    -- اطلاعات اصلی
    start_date        DATE,
    end_date          DATE,
    actual_end_date   DATE,
    status            TEXT NOT NULL DEFAULT 'planning'
                      CHECK (status IN ('planning', 'in_progress', 'on_hold', 'completed', 'cancelled')),
    -- مالی
    budget_amount     DECIMAL(20, 4) NOT NULL DEFAULT 0,
    contract_amount   DECIMAL(20, 4) NOT NULL DEFAULT 0,
    -- اشخاص مرتبط
    manager_user_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    customer_sub_id   UUID REFERENCES floating_subs(id) ON DELETE SET NULL,  -- مشتری پروژه
    -- متادیتا
    progress_percent  INTEGER NOT NULL DEFAULT 0 CHECK (progress_percent >= 0 AND progress_percent <= 100),
    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_project_details_tenant ON project_details(tenant_id);
CREATE INDEX IF NOT EXISTS idx_project_details_status ON project_details(tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_project_details_dates ON project_details(tenant_id, start_date, end_date);
CREATE INDEX IF NOT EXISTS idx_project_details_manager ON project_details(manager_user_id)
  WHERE manager_user_id IS NOT NULL;

COMMENT ON TABLE project_details IS
  'اطلاعات تخصصی پروژه‌ها — extension روی floating_subs برای dimension_type = project';

-- ──────────────────────────────────────────────────────────────────
-- ۳) جدول اختصاصی برای مراکز هزینه (cost centers)
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS cost_center_details (
    floating_sub_id   UUID PRIMARY KEY REFERENCES floating_subs(id) ON DELETE CASCADE,
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    -- نوع مرکز هزینه
    center_type       TEXT NOT NULL DEFAULT 'department'
                      CHECK (center_type IN ('branch', 'department', 'team', 'machine', 'product_line', 'other')),
    -- بودجه سالانه
    annual_budget     DECIMAL(20, 4) NOT NULL DEFAULT 0,
    -- شخص مسئول
    manager_user_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    -- محل (برای شعبه‌ها)
    address           TEXT,
    -- متادیتا
    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cost_center_details_tenant ON cost_center_details(tenant_id);
CREATE INDEX IF NOT EXISTS idx_cost_center_details_type ON cost_center_details(tenant_id, center_type);

COMMENT ON TABLE cost_center_details IS
  'اطلاعات تخصصی مراکز هزینه — extension روی floating_subs برای dimension_type = cost_center';

-- ──────────────────────────────────────────────────────────────────
-- ۴) بودجه برای حساب × بُعد (مرکز هزینه/پروژه)
-- ──────────────────────────────────────────────────────────────────
-- این جدول بودجه را به‌تفکیک account + dimension نگه می‌دارد
-- مثل: «بودجه هزینه آب و برق برای شعبه تهران = ۵۰ میلیون در سال ۱۴۰۳»
CREATE TABLE IF NOT EXISTS dimension_budgets (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id    UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    account_id        UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE CASCADE,
    dimension_type_id UUID NOT NULL REFERENCES dimension_types(id) ON DELETE CASCADE,
    floating_sub_id   UUID NOT NULL REFERENCES floating_subs(id) ON DELETE CASCADE,
    -- بودجه به تفکیک
    annual_budget     DECIMAL(20, 4) NOT NULL DEFAULT 0,
    -- توزیع ماهانه (اختیاری)
    monthly_budget    JSONB NOT NULL DEFAULT '[]',  -- آرایه ۱۲ ماه
    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, fiscal_year_id, account_id, floating_sub_id)
);

CREATE INDEX IF NOT EXISTS idx_dim_budgets_lookup
  ON dimension_budgets(tenant_id, fiscal_year_id, account_id);
CREATE INDEX IF NOT EXISTS idx_dim_budgets_sub
  ON dimension_budgets(tenant_id, floating_sub_id);

-- ──────────────────────────────────────────────────────────────────
-- ۵) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:cost_center:manage', 'ACC', 'cost_center', 'manage', 'مدیریت مراکز هزینه'),
  ('acc:project:manage',     'ACC', 'project',     'manage', 'مدیریت پروژه‌ها'),
  ('acc:dimension_budget:read',   'ACC', 'dimension_budget', 'read',   'مشاهده بودجه ابعاد'),
  ('acc:dimension_budget:manage', 'ACC', 'dimension_budget', 'manage', 'مدیریت بودجه ابعاد'),
  ('acc:report:by_dimension', 'ACC', 'report', 'by_dimension', 'گزارش‌های تحلیلی به تفکیک بُعد')
ON CONFLICT (code) DO NOTHING;

-- اعطا به admin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:cost_center:manage',
    'acc:project:manage',
    'acc:dimension_budget:read',
    'acc:dimension_budget:manage',
    'acc:report:by_dimension'
  )
ON CONFLICT DO NOTHING;
