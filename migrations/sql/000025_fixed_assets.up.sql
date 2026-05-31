-- ════════════════════════════════════════════════════════════════════════════
-- ماژول دارایی‌های ثابت (Fixed Assets)
--
-- این ماژول مدیریت کاملی برای دارایی‌های ثابت فراهم می‌کند:
--   • گروه‌بندی دارایی‌ها بر اساس نوع (ساختمان، ماشین‌آلات، ...)
--   • ثبت دارایی با شماره دارایی، تاریخ خرید، بهای تمام‌شده، عمر مفید
--   • سه روش استهلاک: خطی، نزولی، تولیدی (واحد تولید)
--   • محاسبه ماهانه استهلاک و ثبت در پایگاه (Depreciation Schedule)
--   • صدور سند حسابداری ماهانه استهلاک (Aggregated)
--   • مدیریت تعمیرات و نگه‌داری
--   • واگذاری/فروش/خروج دارایی + ثبت سند سود و زیان واگذاری
-- ════════════════════════════════════════════════════════════════════════════

-- ── ۱) ماژول و سطح دسترسی ────────────────────────────────────────────────

INSERT INTO modules (code, name, description, is_active) VALUES
  ('FA', 'دارایی‌های ثابت', 'مدیریت دارایی‌های ثابت، استهلاک، تعمیرات و واگذاری', TRUE)
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('fa:category:read',         'FA', 'category',     'read',     'مشاهده گروه‌های دارایی'),
  ('fa:category:create',       'FA', 'category',     'create',   'ایجاد گروه دارایی'),
  ('fa:category:update',       'FA', 'category',     'update',   'ویرایش گروه دارایی'),
  ('fa:category:delete',       'FA', 'category',     'delete',   'حذف گروه دارایی'),
  ('fa:asset:read',            'FA', 'asset',        'read',     'مشاهده دارایی'),
  ('fa:asset:create',          'FA', 'asset',        'create',   'ثبت دارایی'),
  ('fa:asset:update',          'FA', 'asset',        'update',   'ویرایش دارایی'),
  ('fa:asset:delete',          'FA', 'asset',        'delete',   'حذف دارایی'),
  ('fa:depreciation:read',     'FA', 'depreciation', 'read',     'مشاهده استهلاک'),
  ('fa:depreciation:run',      'FA', 'depreciation', 'run',      'اجرای استهلاک ماهانه'),
  ('fa:depreciation:finalize', 'FA', 'depreciation', 'finalize', 'قطعی‌سازی استهلاک و سند'),
  ('fa:maintenance:read',      'FA', 'maintenance',  'read',     'مشاهده تعمیرات'),
  ('fa:maintenance:create',    'FA', 'maintenance',  'create',   'ثبت تعمیر'),
  ('fa:disposal:read',         'FA', 'disposal',     'read',     'مشاهده واگذاری'),
  ('fa:disposal:create',       'FA', 'disposal',     'create',   'ثبت واگذاری دارایی')
ON CONFLICT (code) DO NOTHING;

-- ── ۲) Enum types ────────────────────────────────────────────────────────

CREATE TYPE fa_depreciation_method AS ENUM (
  'straight_line',   -- خطی (پیش‌فرض)
  'declining',       -- نزولی (با نرخ ثابت بر مانده)
  'units_of_production'  -- واحد تولید
);

CREATE TYPE fa_asset_status AS ENUM (
  'active',         -- فعال
  'under_repair',   -- در حال تعمیر
  'idle',           -- متوقف / استفاده‌نشده
  'disposed',       -- واگذار شده
  'written_off'     -- معدوم شده
);

CREATE TYPE fa_period_status AS ENUM (
  'open',           -- باز
  'calculated',     -- محاسبه شده
  'finalized'       -- قطعی + سند صادر شده
);

CREATE TYPE fa_disposal_type AS ENUM (
  'sale',           -- فروش
  'scrap',          -- اوراق
  'write_off',      -- معدوم‌سازی
  'transfer'        -- انتقال (به انبار/شعبه دیگر)
);

CREATE TYPE fa_maintenance_type AS ENUM (
  'routine',        -- نگه‌داری دوره‌ای
  'repair',         -- تعمیر
  'overhaul',       -- اورهال / تعمیر اساسی
  'inspection'      -- بازرسی
);

-- ── ۳) Asset Category (گروه دارایی) ────────────────────────────────────

CREATE TABLE fa_categories (
  id                            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id                     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  code                          VARCHAR(20) NOT NULL,
  name                          VARCHAR(150) NOT NULL,
  -- ارتباط با سرفصل‌های پیش‌فرض حسابداری (در seed خودکار پر می‌شود)
  cost_account_code             VARCHAR(20),   -- مثل 1114 ماشین‌آلات
  accumulated_dep_account_code  VARCHAR(20),   -- مثل 1124 استهلاک انباشته
  dep_expense_account_code      VARCHAR(20),   -- مثل 5142 هزینه استهلاک ماشین‌آلات
  -- پیش‌فرض‌های استهلاک
  default_useful_life_years     INT NOT NULL DEFAULT 5 CHECK (default_useful_life_years > 0),
  default_dep_method            fa_depreciation_method NOT NULL DEFAULT 'straight_line',
  default_salvage_percent       NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (default_salvage_percent >= 0 AND default_salvage_percent < 100),
  is_active                     BOOLEAN NOT NULL DEFAULT TRUE,
  notes                         TEXT,
  created_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, code)
);

CREATE INDEX idx_fa_categories_tenant ON fa_categories(tenant_id) WHERE is_active = TRUE;

-- ── ۴) Asset (دارایی ثابت) ─────────────────────────────────────────────

CREATE TABLE fa_assets (
  id                            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id                     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  category_id                   UUID NOT NULL REFERENCES fa_categories(id) ON DELETE RESTRICT,
  asset_no                      VARCHAR(50) NOT NULL,           -- شماره دارایی (مثلاً FA-000001)
  name                          VARCHAR(200) NOT NULL,
  description                   TEXT,
  serial_no                     VARCHAR(100),                   -- شماره سریال
  -- مالی
  purchase_date                 DATE NOT NULL,
  in_service_date               DATE NOT NULL,                  -- تاریخ بهره‌برداری
  acquisition_cost              NUMERIC(20,2) NOT NULL CHECK (acquisition_cost > 0),
  salvage_value                 NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (salvage_value >= 0),
  -- استهلاک
  depreciation_method           fa_depreciation_method NOT NULL DEFAULT 'straight_line',
  useful_life_months            INT NOT NULL CHECK (useful_life_months > 0),  -- عمر مفید به ماه
  declining_rate                NUMERIC(7,4),                   -- نرخ سالانه برای روش نزولی (مثل 0.20)
  -- برای روش units_of_production
  total_units                   NUMERIC(20,2),                  -- کل واحدهای قابل تولید
  units_produced_to_date        NUMERIC(20,2) NOT NULL DEFAULT 0,
  -- وضعیت
  status                        fa_asset_status NOT NULL DEFAULT 'active',
  location                      VARCHAR(200),
  custodian_employee_id         UUID REFERENCES pay_employees(id) ON DELETE SET NULL,
  -- تجمیعی‌ها (cache شده برای سرعت)
  accumulated_depreciation      NUMERIC(20,2) NOT NULL DEFAULT 0,
  last_depreciated_date         DATE,
  -- واگذاری
  disposal_date                 DATE,
  disposal_amount               NUMERIC(20,2),
  -- audit
  created_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, asset_no)
);

CREATE INDEX idx_fa_assets_tenant_status ON fa_assets(tenant_id, status);
CREATE INDEX idx_fa_assets_category ON fa_assets(tenant_id, category_id);
CREATE INDEX idx_fa_assets_active_dep ON fa_assets(tenant_id, status, last_depreciated_date)
  WHERE status = 'active';

-- ── ۵) Depreciation Period (دوره استهلاک) ──────────────────────────────

CREATE TABLE fa_depreciation_periods (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  fiscal_year_id      UUID REFERENCES fiscal_years(id) ON DELETE SET NULL,
  year_jalali         INT NOT NULL CHECK (year_jalali BETWEEN 1300 AND 1500),
  month_jalali        INT NOT NULL CHECK (month_jalali BETWEEN 1 AND 12),
  period_no           VARCHAR(20) NOT NULL,                     -- مثل FA-1404-08
  end_date            DATE NOT NULL,                            -- تاریخ پایان دوره
  status              fa_period_status NOT NULL DEFAULT 'open',
  journal_entry_id    UUID,                                     -- سند صادر شده (بعد از finalize)
  finalized_at        TIMESTAMPTZ,
  finalized_by        UUID REFERENCES users(id) ON DELETE SET NULL,
  notes               TEXT,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, year_jalali, month_jalali)
);

CREATE INDEX idx_fa_dep_periods_tenant ON fa_depreciation_periods(tenant_id, year_jalali DESC, month_jalali DESC);

-- ── ۶) Depreciation Schedule (سطر استهلاک ماهانه) ──────────────────────
-- هر سطر یک دارایی × یک ماه = یک رکورد استهلاک

CREATE TABLE fa_depreciation_lines (
  id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id             UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  period_id             UUID NOT NULL REFERENCES fa_depreciation_periods(id) ON DELETE CASCADE,
  asset_id              UUID NOT NULL REFERENCES fa_assets(id) ON DELETE RESTRICT,
  category_id           UUID NOT NULL REFERENCES fa_categories(id) ON DELETE RESTRICT,
  -- محاسبه
  opening_book_value    NUMERIC(20,2) NOT NULL,
  depreciation_amount   NUMERIC(20,2) NOT NULL CHECK (depreciation_amount >= 0),
  closing_book_value    NUMERIC(20,2) NOT NULL,
  method_used           fa_depreciation_method NOT NULL,
  notes                 TEXT,
  created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, period_id, asset_id)
);

CREATE INDEX idx_fa_dep_lines_period ON fa_depreciation_lines(tenant_id, period_id);
CREATE INDEX idx_fa_dep_lines_asset ON fa_depreciation_lines(tenant_id, asset_id);

-- ── ۷) Maintenance (تعمیرات) ──────────────────────────────────────────

CREATE TABLE fa_maintenance (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id            UUID NOT NULL REFERENCES fa_assets(id) ON DELETE RESTRICT,
  maintenance_no      VARCHAR(50) NOT NULL,                     -- مثل MNT-000001
  maintenance_type    fa_maintenance_type NOT NULL DEFAULT 'repair',
  maintenance_date    DATE NOT NULL,
  description         TEXT NOT NULL,
  cost                NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (cost >= 0),
  vendor              VARCHAR(200),                             -- نام تأمین‌کننده/تعمیرکار
  capitalize          BOOLEAN NOT NULL DEFAULT FALSE,           -- آیا به بهای تمام‌شده اضافه شود
  performed_by        UUID REFERENCES pay_employees(id) ON DELETE SET NULL,
  journal_entry_id    UUID,
  notes               TEXT,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, maintenance_no)
);

CREATE INDEX idx_fa_maint_asset ON fa_maintenance(tenant_id, asset_id, maintenance_date DESC);

-- ── ۸) Disposal (واگذاری دارایی) ──────────────────────────────────────

CREATE TABLE fa_disposals (
  id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id                   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id                    UUID NOT NULL REFERENCES fa_assets(id) ON DELETE RESTRICT,
  disposal_no                 VARCHAR(50) NOT NULL,
  disposal_type               fa_disposal_type NOT NULL,
  disposal_date               DATE NOT NULL,
  -- وضعیت دارایی در زمان واگذاری
  acquisition_cost_snapshot   NUMERIC(20,2) NOT NULL,
  accumulated_dep_snapshot    NUMERIC(20,2) NOT NULL,
  book_value_snapshot         NUMERIC(20,2) NOT NULL,           -- = cost - accDep
  -- مبلغ واگذاری
  sale_amount                 NUMERIC(20,2) NOT NULL DEFAULT 0 CHECK (sale_amount >= 0),
  gain_loss                   NUMERIC(20,2) NOT NULL DEFAULT 0, -- = sale - book (مثبت سود، منفی زیان)
  buyer_name                  VARCHAR(200),
  reason                      TEXT,
  journal_entry_id            UUID,
  created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (tenant_id, disposal_no)
);

CREATE INDEX idx_fa_disposal_asset ON fa_disposals(tenant_id, asset_id);
CREATE INDEX idx_fa_disposal_date ON fa_disposals(tenant_id, disposal_date DESC);

-- ── ۹) Seed دسته‌بندی‌های پیش‌فرض (idempotent) ─────────────────────────
-- نکته: این داده‌ها هنگام Create Tenant از طریق usecase وارد می‌شوند
-- (مثل seed CoA). اینجا فقط comment برای رفرنس.
--
-- ۶ دسته پیش‌فرض با نگاشت به سرفصل‌های موجود:
--   • CAT-BLDG  ساختمان        → cost=1112  accDep=1122  expense=5141
--   • CAT-MACH  ماشین‌آلات       → cost=1114  accDep=1124  expense=5142
--   • CAT-FURN  اثاثیه          → cost=1115  accDep=1125  expense=5143
--   • CAT-VEHI  وسایل نقلیه      → cost=1116  accDep=1126  expense=5144
--   • CAT-TOOL  ابزار و قالب     → cost=1117  accDep=1127  expense=5145
--   • CAT-COMP  تجهیزات کامپیوتر → cost=1118  accDep=1128  expense=5146
