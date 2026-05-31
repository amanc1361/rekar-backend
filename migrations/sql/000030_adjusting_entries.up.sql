-- ════════════════════════════════════════════════════════════════════
-- Migration 000030: Period-End Adjusting Entries
-- — مدیریت تعدیلات پایان دوره (پیش‌پرداخت، پیش‌دریافت، معوقات، ذخایر)
-- — اجرای خودکار در پایان دوره + معکوس‌سازی در ابتدای دوره بعد
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) جدول adjusting_entries — تعریف تعدیلات
-- ──────────────────────────────────────────────────────────────────
-- هر رکورد یک تعدیل تعریف می‌کند که می‌تواند تکرارشونده یا یک‌بار باشد
CREATE TABLE IF NOT EXISTS adjusting_entries (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id    UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,

    -- نوع تعدیل
    adjustment_type   TEXT NOT NULL CHECK (adjustment_type IN (
        'prepaid_expense',     -- پیش‌پرداخت هزینه (دارایی → هزینه)
        'unearned_revenue',    -- پیش‌دریافت درآمد (بدهی → درآمد)
        'accrued_expense',     -- هزینه معوق (هزینه → بدهی)
        'accrued_revenue',     -- درآمد معوق (دارایی → درآمد)
        'depreciation',        -- استهلاک (هزینه استهلاک → استهلاک انباشته)
        'bad_debt_provision',  -- ذخیره مطالبات مشکوک‌الوصول
        'inventory_adjustment',-- تعدیل موجودی انبار
        'custom'               -- سفارشی
    )),

    -- اطلاعات اصلی
    title             VARCHAR(255) NOT NULL,
    description       TEXT,

    -- مبلغ
    total_amount      DECIMAL(20, 4) NOT NULL,

    -- حساب‌های درگیر
    debit_account_id  UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    credit_account_id UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,

    -- زمان‌بندی
    adjustment_date   DATE NOT NULL,  -- تاریخ سند تعدیل (معمولاً پایان دوره)
    reverse_date      DATE,           -- تاریخ سند معکوس (معمولاً ابتدای دوره بعد)

    -- وضعیت اجرا
    status            TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending',     -- در انتظار اجرا
        'executed',    -- اجرا شده — سند تعدیل ثبت شده
        'reversed',    -- معکوس شده — سند ابتدای دوره بعد هم ثبت شده
        'cancelled'    -- لغو شده
    )),
    -- سندهای ایجاد شده
    adjustment_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    reversal_entry_id   UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    -- اطلاعات تکمیلی
    is_recurring      BOOLEAN NOT NULL DEFAULT FALSE,  -- آیا هر سال خودکار تکرار شود
    auto_reverse      BOOLEAN NOT NULL DEFAULT TRUE,   -- آیا در ابتدای دوره بعد معکوس شود
    notes             TEXT,

    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (debit_account_id != credit_account_id),
    CHECK (total_amount > 0)
);

CREATE INDEX IF NOT EXISTS idx_adj_entries_tenant_fy
  ON adjusting_entries(tenant_id, fiscal_year_id);
CREATE INDEX IF NOT EXISTS idx_adj_entries_status
  ON adjusting_entries(tenant_id, fiscal_year_id, status);
CREATE INDEX IF NOT EXISTS idx_adj_entries_type
  ON adjusting_entries(tenant_id, adjustment_type);
CREATE INDEX IF NOT EXISTS idx_adj_entries_date
  ON adjusting_entries(tenant_id, adjustment_date);

COMMENT ON TABLE adjusting_entries IS
  'تعدیلات پایان دوره — پیش‌پرداخت، پیش‌دریافت، معوقات، ذخایر و سایر تعدیلات';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول adjustment_schedule — برای تعدیلات تقسیمی (مثل پیش‌پرداخت)
-- ──────────────────────────────────────────────────────────────────
-- یک پیش‌پرداخت ۱۲ماهه را به ۱۲ سند ماهانه تقسیم می‌کند
CREATE TABLE IF NOT EXISTS adjustment_schedules (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    adjusting_entry_id UUID NOT NULL REFERENCES adjusting_entries(id) ON DELETE CASCADE,

    -- بخش زمانی
    period_no         INTEGER NOT NULL,    -- شماره دوره (۱، ۲، ...)
    period_date       DATE NOT NULL,       -- تاریخ این دوره
    amount            DECIMAL(20, 4) NOT NULL,

    -- وضعیت
    status            TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    journal_entry_id  UUID REFERENCES journal_entries(id) ON DELETE SET NULL,

    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(adjusting_entry_id, period_no)
);

CREATE INDEX IF NOT EXISTS idx_adj_schedules_entry
  ON adjustment_schedules(adjusting_entry_id);
CREATE INDEX IF NOT EXISTS idx_adj_schedules_pending
  ON adjustment_schedules(tenant_id, period_date)
  WHERE status = 'pending';

COMMENT ON TABLE adjustment_schedules IS
  'برنامه‌بندی تعدیلات تقسیمی (مثل پیش‌پرداخت چندماهه)';

-- ──────────────────────────────────────────────────────────────────
-- ۳) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:adjusting:read',    'ACC', 'adjusting', 'read',    'مشاهده تعدیلات پایان دوره'),
  ('acc:adjusting:manage',  'ACC', 'adjusting', 'manage',  'مدیریت تعدیلات (افزودن، ویرایش، حذف)'),
  ('acc:adjusting:execute', 'ACC', 'adjusting', 'execute', 'اجرای تعدیلات و صدور سند')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN ('acc:adjusting:read', 'acc:adjusting:manage', 'acc:adjusting:execute')
ON CONFLICT DO NOTHING;
