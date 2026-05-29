-- ─────────────────────────────────────────────────────────────────
-- 000024: ماژول حقوق و دستمزد
-- ─────────────────────────────────────────────────────────────────

-- 1) ثبت ماژول
INSERT INTO modules (code, name, description, sort_order)
VALUES ('PAY', 'حقوق و دستمزد', 'مدیریت پرسنل، احکام، فیش حقوقی، بیمه و مالیات', 60)
ON CONFLICT (code) DO NOTHING;

-- مجوزها
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
('pay:employee:read',     'PAY', 'employee', 'read',   'مشاهده پرسنل'),
('pay:employee:create',   'PAY', 'employee', 'create', 'ایجاد پرسنل'),
('pay:employee:update',   'PAY', 'employee', 'update', 'ویرایش پرسنل'),
('pay:employee:delete',   'PAY', 'employee', 'delete', 'حذف پرسنل'),
('pay:contract:read',     'PAY', 'contract', 'read',   'مشاهده احکام'),
('pay:contract:create',   'PAY', 'contract', 'create', 'ایجاد حکم'),
('pay:contract:update',   'PAY', 'contract', 'update', 'ویرایش حکم'),
('pay:contract:delete',   'PAY', 'contract', 'delete', 'حذف حکم'),
('pay:period:read',       'PAY', 'period',   'read',   'مشاهده دوره‌های حقوقی'),
('pay:period:create',     'PAY', 'period',   'create', 'ایجاد دوره حقوقی'),
('pay:period:calculate',  'PAY', 'period',   'update', 'محاسبه دوره'),
('pay:period:finalize',   'PAY', 'period',   'update', 'قطعی‌سازی دوره'),
('pay:slip:read',         'PAY', 'slip',     'read',   'مشاهده فیش حقوقی'),
('pay:slip:update',       'PAY', 'slip',     'update', 'ویرایش فیش'),
('pay:slip:pay',          'PAY', 'slip',     'update', 'ثبت پرداخت فیش'),
('pay:loan:read',         'PAY', 'loan',     'read',   'مشاهده وام'),
('pay:loan:create',       'PAY', 'loan',     'create', 'ایجاد وام'),
('pay:loan:update',       'PAY', 'loan',     'update', 'ویرایش وام'),
('pay:settings:read',     'PAY', 'settings', 'read',   'مشاهده تنظیمات حقوق و دستمزد'),
('pay:settings:update',   'PAY', 'settings', 'update', 'ویرایش تنظیمات حقوق و دستمزد')
ON CONFLICT (code) DO NOTHING;

-- 2) دپارتمان‌ها
CREATE TABLE pay_departments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code        VARCHAR(50) NOT NULL,
    name        VARCHAR(200) NOT NULL,
    description TEXT,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_pay_dept_tenant ON pay_departments(tenant_id);

-- 3) سمت‌ها
CREATE TABLE pay_positions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code          VARCHAR(50) NOT NULL,
    title         VARCHAR(200) NOT NULL,
    department_id UUID REFERENCES pay_departments(id) ON DELETE SET NULL,
    description   TEXT,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_pay_position_tenant ON pay_positions(tenant_id);

-- 4) پرسنل
CREATE TYPE employee_gender AS ENUM ('male', 'female');
CREATE TYPE marital_status_t AS ENUM ('single', 'married', 'divorced', 'widowed');
CREATE TYPE employee_status AS ENUM ('active', 'inactive', 'terminated');

CREATE TABLE pay_employees (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    personnel_code        VARCHAR(50) NOT NULL,
    national_id           VARCHAR(20) NOT NULL,
    first_name            VARCHAR(100) NOT NULL,
    last_name             VARCHAR(100) NOT NULL,
    father_name           VARCHAR(100),
    birth_date            DATE,
    gender                employee_gender,
    marital_status        marital_status_t,
    dependent_count       INT NOT NULL DEFAULT 0,
    child_count           INT NOT NULL DEFAULT 0,
    phone                 VARCHAR(20),
    email                 VARCHAR(200),
    address               TEXT,
    bank_name             VARCHAR(100),
    bank_account_no       VARCHAR(50),
    bank_sheba            VARCHAR(50),
    insurance_no          VARCHAR(50),
    tax_file_no           VARCHAR(50),
    hire_date             DATE NOT NULL,
    termination_date      DATE,
    termination_reason    TEXT,
    status                employee_status NOT NULL DEFAULT 'active',
    department_id         UUID REFERENCES pay_departments(id) ON DELETE SET NULL,
    position_id           UUID REFERENCES pay_positions(id) ON DELETE SET NULL,
    notes                 TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, personnel_code),
    UNIQUE (tenant_id, national_id)
);
CREATE INDEX idx_pay_employee_tenant_status ON pay_employees(tenant_id, status);
CREATE INDEX idx_pay_employee_dept ON pay_employees(tenant_id, department_id);

-- 5) احکام استخدام
CREATE TYPE contract_type_t AS ENUM ('permanent', 'temporary', 'project', 'hourly');

CREATE TABLE pay_contracts (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    employee_id                 UUID NOT NULL REFERENCES pay_employees(id) ON DELETE RESTRICT,
    contract_no                 VARCHAR(50) NOT NULL,
    contract_type               contract_type_t NOT NULL DEFAULT 'permanent',
    position_id                 UUID REFERENCES pay_positions(id) ON DELETE SET NULL,
    start_date                  DATE NOT NULL,
    end_date                    DATE,
    working_days_per_month      INT NOT NULL DEFAULT 30,
    working_hours_per_day       NUMERIC(5,2) NOT NULL DEFAULT 8,
    -- مزایا (ماهانه)
    base_salary                 NUMERIC(20,2) NOT NULL DEFAULT 0,
    housing_allowance           NUMERIC(20,2) NOT NULL DEFAULT 0,
    food_allowance              NUMERIC(20,2) NOT NULL DEFAULT 0,
    child_allowance_per_child   NUMERIC(20,2) NOT NULL DEFAULT 0,
    transportation_allowance    NUMERIC(20,2) NOT NULL DEFAULT 0,
    other_allowances            JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- پرچم‌ها
    insurance_includes          BOOLEAN NOT NULL DEFAULT TRUE,
    tax_includes                BOOLEAN NOT NULL DEFAULT TRUE,
    is_active                   BOOLEAN NOT NULL DEFAULT TRUE,
    notes                       TEXT,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, contract_no)
);
CREATE INDEX idx_pay_contract_employee ON pay_contracts(tenant_id, employee_id);
CREATE INDEX idx_pay_contract_active ON pay_contracts(tenant_id, is_active) WHERE is_active = TRUE;

-- 6) دوره‌های حقوقی
CREATE TYPE payroll_period_status AS ENUM ('open', 'calculated', 'finalized');

CREATE TABLE pay_periods (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id  UUID REFERENCES fiscal_years(id) ON DELETE SET NULL,
    year_jalali     INT NOT NULL,
    month_jalali    INT NOT NULL CHECK (month_jalali BETWEEN 1 AND 12),
    period_no       VARCHAR(20) NOT NULL,
    start_date      DATE NOT NULL,
    end_date        DATE NOT NULL,
    status          payroll_period_status NOT NULL DEFAULT 'open',
    journal_entry_id UUID,
    finalized_at    TIMESTAMPTZ,
    finalized_by    UUID,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, year_jalali, month_jalali)
);
CREATE INDEX idx_pay_period_tenant_status ON pay_periods(tenant_id, status);

-- 7) فیش‌های حقوقی
CREATE TYPE payroll_slip_status AS ENUM ('draft', 'finalized', 'paid', 'cancelled');
CREATE TYPE payroll_payment_method AS ENUM ('bank_transfer', 'cash', 'cheque');

CREATE TABLE pay_slips (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    period_id                   UUID NOT NULL REFERENCES pay_periods(id) ON DELETE CASCADE,
    employee_id                 UUID NOT NULL REFERENCES pay_employees(id) ON DELETE RESTRICT,
    contract_id                 UUID NOT NULL REFERENCES pay_contracts(id) ON DELETE RESTRICT,
    slip_no                     VARCHAR(50) NOT NULL,
    -- روزها
    working_days                NUMERIC(5,2) NOT NULL DEFAULT 30,
    vacation_days               NUMERIC(5,2) NOT NULL DEFAULT 0,
    sick_days                   NUMERIC(5,2) NOT NULL DEFAULT 0,
    unpaid_leave_days           NUMERIC(5,2) NOT NULL DEFAULT 0,
    overtime_hours              NUMERIC(8,2) NOT NULL DEFAULT 0,
    -- دریافتی‌ها
    base_salary_actual          NUMERIC(20,2) NOT NULL DEFAULT 0,
    housing_allowance           NUMERIC(20,2) NOT NULL DEFAULT 0,
    food_allowance              NUMERIC(20,2) NOT NULL DEFAULT 0,
    child_allowance             NUMERIC(20,2) NOT NULL DEFAULT 0,
    transportation_allowance    NUMERIC(20,2) NOT NULL DEFAULT 0,
    overtime_amount             NUMERIC(20,2) NOT NULL DEFAULT 0,
    bonus                       NUMERIC(20,2) NOT NULL DEFAULT 0,
    other_earnings              JSONB NOT NULL DEFAULT '[]'::jsonb,
    total_earnings              NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- کسورات
    insurance_employee_share    NUMERIC(20,2) NOT NULL DEFAULT 0,
    insurance_employer_share    NUMERIC(20,2) NOT NULL DEFAULT 0,
    unemployment_insurance      NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax                         NUMERIC(20,2) NOT NULL DEFAULT 0,
    loan_deduction              NUMERIC(20,2) NOT NULL DEFAULT 0,
    advance_deduction           NUMERIC(20,2) NOT NULL DEFAULT 0,
    other_deductions            JSONB NOT NULL DEFAULT '[]'::jsonb,
    total_deductions            NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- خالص پرداختی
    net_payable                 NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- پرداخت
    status                      payroll_slip_status NOT NULL DEFAULT 'draft',
    payment_method              payroll_payment_method,
    payment_date                DATE,
    payment_ref                 VARCHAR(100),
    paid_at                     TIMESTAMPTZ,
    notes                       TEXT,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, slip_no),
    UNIQUE (tenant_id, period_id, employee_id)
);
CREATE INDEX idx_pay_slip_period ON pay_slips(period_id);
CREATE INDEX idx_pay_slip_employee ON pay_slips(tenant_id, employee_id);
CREATE INDEX idx_pay_slip_status ON pay_slips(tenant_id, status);

-- 8) وام‌ها
CREATE TYPE loan_type_t AS ENUM ('salary_advance', 'personal', 'emergency', 'other');
CREATE TYPE loan_status AS ENUM ('active', 'paid_off', 'cancelled');

CREATE TABLE pay_loans (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    employee_id         UUID NOT NULL REFERENCES pay_employees(id) ON DELETE RESTRICT,
    loan_no             VARCHAR(50) NOT NULL,
    loan_type           loan_type_t NOT NULL DEFAULT 'personal',
    principal_amount    NUMERIC(20,2) NOT NULL CHECK (principal_amount > 0),
    installment_amount  NUMERIC(20,2) NOT NULL CHECK (installment_amount > 0),
    installment_count   INT NOT NULL CHECK (installment_count > 0),
    paid_installments   INT NOT NULL DEFAULT 0,
    start_date          DATE NOT NULL,
    status              loan_status NOT NULL DEFAULT 'active',
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, loan_no)
);
CREATE INDEX idx_pay_loan_employee ON pay_loans(tenant_id, employee_id);
CREATE INDEX idx_pay_loan_active ON pay_loans(tenant_id, status) WHERE status = 'active';

-- 9) تنظیمات سالانه حقوق و دستمزد
CREATE TABLE pay_settings (
    id                              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    year_jalali                     INT NOT NULL,
    -- حداقل‌ها
    minimum_wage_monthly            NUMERIC(20,2) NOT NULL DEFAULT 0,
    minimum_housing                 NUMERIC(20,2) NOT NULL DEFAULT 0,
    minimum_food                    NUMERIC(20,2) NOT NULL DEFAULT 0,
    child_allowance_default         NUMERIC(20,2) NOT NULL DEFAULT 0,
    -- بیمه
    insurance_employee_rate         NUMERIC(5,2) NOT NULL DEFAULT 7.00,
    insurance_employer_rate         NUMERIC(5,2) NOT NULL DEFAULT 20.00,
    unemployment_rate               NUMERIC(5,2) NOT NULL DEFAULT 3.00,
    -- مالیات
    tax_exemption_monthly           NUMERIC(20,2) NOT NULL DEFAULT 0,
    tax_brackets                    JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- اضافه‌کاری
    overtime_rate_multiplier        NUMERIC(5,2) NOT NULL DEFAULT 1.40,
    -- سرفصل‌های پیش‌فرض
    salary_expense_account_id       UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    employer_insurance_account_id   UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    salary_payable_account_id       UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    insurance_payable_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    tax_payable_account_id          UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    loan_receivable_account_id      UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    created_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, year_jalali)
);
CREATE INDEX idx_pay_settings_tenant ON pay_settings(tenant_id);
