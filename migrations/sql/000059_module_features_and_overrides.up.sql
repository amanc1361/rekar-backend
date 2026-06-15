-- 000059_module_features_and_overrides
-- کنترل نمایش/فعال‌سازی ماژول‌ها و زیرمجموعه‌ها:
--   1) module_features: زیرمجموعه‌های هر ماژول (کاتالوگ)
--   2) tenant_module_overrides: بازنویسی در سطح یک شرکت خاص (بالاترین اولویت)
-- منطق نهایی نمایش: (ماژول‌های پلن) سپس override شرکت اعمال می‌شود؛
-- override شرکت می‌تواند چیزی خارج پلن را هم روشن کند.

-- ── زیرمجموعه‌های ماژول‌ها (کاتالوگ سراسری) ──
CREATE TABLE IF NOT EXISTS module_features (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_code   VARCHAR(20) NOT NULL REFERENCES modules(code) ON DELETE CASCADE,
    feature_code  VARCHAR(40) NOT NULL,   -- یکتا در سطح کل سیستم
    name          VARCHAR(120) NOT NULL,
    description   TEXT,
    sort_order    SMALLINT NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,  -- خاموش‌کردن سراسری یک زیرمجموعه برای همه
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (feature_code)
);
CREATE INDEX IF NOT EXISTS idx_module_features_module ON module_features(module_code, sort_order);

-- ── بازنویسی در سطح شرکت ──
-- feature_code = NULL یعنی override روی کل ماژول است؛ در غیر این صورت روی یک زیرمجموعه.
CREATE TABLE IF NOT EXISTS tenant_module_overrides (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    module_code   VARCHAR(20) NOT NULL REFERENCES modules(code) ON DELETE CASCADE,
    feature_code  VARCHAR(40),            -- NULL = کل ماژول
    is_enabled    BOOLEAN NOT NULL,       -- TRUE=روشن (حتی خارج پلن) ، FALSE=خاموش
    note          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- یکتایی: هر (شرکت، ماژول، زیرمجموعه) فقط یک override.
-- چون feature_code می‌تواند NULL باشد، از COALESCE در یک ایندکس عبارتی استفاده می‌کنیم.
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenant_override
    ON tenant_module_overrides (tenant_id, module_code, COALESCE(feature_code, ''));
CREATE INDEX IF NOT EXISTS idx_tenant_override_tenant ON tenant_module_overrides(tenant_id);

-- ── seed زیرمجموعه‌های کلیدی ──
-- حسابداری
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('ACC','acc.journal','اسناد حسابداری',1),
  ('ACC','acc.coa','سرفصل‌ها (کدینگ)',2),
  ('ACC','acc.reports','گزارش‌های مالی',3),
  ('ACC','acc.dashboard','داشبورد مالی',4),
  ('ACC','acc.fiscal_year','سال مالی',5)
ON CONFLICT (feature_code) DO NOTHING;
-- فروش
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('SAL','sal.invoices','فاکتورها',1),
  ('SAL','sal.customers','مشتریان',2),
  ('SAL','sal.payments','دریافت‌ها',3),
  ('SAL','sal.reports','گزارش‌های فروش',4),
  ('SAL','sal.agents','بازاریاب‌ها و کمیسیون',5)
ON CONFLICT (feature_code) DO NOTHING;
-- انبار
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('INV','inv.products','کالاها',1),
  ('INV','inv.documents','رسید و حواله',2),
  ('INV','inv.stock','موجودی و کاردکس',3),
  ('INV','inv.reports','گزارش‌های انبار',4)
ON CONFLICT (feature_code) DO NOTHING;
-- خرید
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('PURCHASES','pur.invoices','فاکتورهای خرید',1),
  ('PURCHASES','pur.suppliers','تأمین‌کنندگان',2),
  ('PURCHASES','pur.payments','پرداخت‌ها',3),
  ('PURCHASES','pur.reports','گزارش‌های خرید',4)
ON CONFLICT (feature_code) DO NOTHING;
-- خزانه‌داری
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('TREASURY','tre.cashbox','صندوق',1),
  ('TREASURY','tre.bank','بانک',2),
  ('TREASURY','tre.cheques','چک‌ها',3),
  ('TREASURY','tre.reconcile','مغایرت‌گیری بانکی',4)
ON CONFLICT (feature_code) DO NOTHING;
-- تولید
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('PRD','prd.bom','فرمول ساخت (BOM)',1),
  ('PRD','prd.orders','سفارش تولید',2),
  ('PRD','prd.costing','بهای تمام‌شده',3)
ON CONFLICT (feature_code) DO NOTHING;
-- حقوق و دستمزد
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('PAY','pay.employees','پرسنل',1),
  ('PAY','pay.slips','فیش حقوقی',2),
  ('PAY','pay.reports','گزارش‌های حقوق',3)
ON CONFLICT (feature_code) DO NOTHING;
-- دارایی ثابت
INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('FA','fa.assets','دارایی‌ها',1),
  ('FA','fa.depreciation','استهلاک',2)
ON CONFLICT (feature_code) DO NOTHING;
