-- ════════════════════════════════════════════════════════════════════
-- Migration 000027: Soft Delete for Journal Entries
-- — افزودن قابلیت soft delete با ثبت دلیل و مهر زمانی
-- — سندهای حذف‌شده در گزارش‌ها مخفی می‌شوند ولی فیزیکاً پاک نمی‌شوند
-- — قابل بازیابی توسط ادمین
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE journal_entries
  ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS deleted_by UUID REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS delete_reason TEXT;

-- index برای پرس‌وجوی سندهای حذف‌شده
CREATE INDEX IF NOT EXISTS idx_je_deleted_at ON journal_entries(tenant_id, deleted_at)
  WHERE deleted_at IS NOT NULL;

-- index برای پرس‌وجوی سندهای فعال (مخفی شدن حذف‌شده‌ها) — مهم برای performance
CREATE INDEX IF NOT EXISTS idx_je_active ON journal_entries(tenant_id, fiscal_year_id)
  WHERE deleted_at IS NULL;

-- ──────────────────────────────────────────────────────────────────
-- permissions جدید
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:journal:soft_delete',  'ACC', 'journal', 'soft_delete', 'حذف نرم سند قطعی'),
  ('acc:journal:restore',      'ACC', 'journal', 'restore',     'بازیابی سند حذف‌شده'),
  ('acc:journal:list_deleted', 'ACC', 'journal', 'list_deleted','مشاهده اسناد حذف‌شده'),
  ('acc:journal:renumber',     'ACC', 'journal', 'renumber',    'فشرده‌سازی شماره‌گذاری')
ON CONFLICT (code) DO NOTHING;

-- اعطا به admin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:journal:soft_delete',
    'acc:journal:restore',
    'acc:journal:list_deleted',
    'acc:journal:renumber'
  )
ON CONFLICT DO NOTHING;

-- ──────────────────────────────────────────────────────────────────
-- اضافه‌کردن flag به sequence settings (در tenant_settings یا جدا)
-- ──────────────────────────────────────────────────────────────────

-- استفاده از یک setting سراسری در tenant_settings
ALTER TABLE tenant_settings
  ADD COLUMN IF NOT EXISTS numbering_mode TEXT NOT NULL DEFAULT 'gap_allowed'
    CHECK (numbering_mode IN ('gap_allowed', 'compact'));

COMMENT ON COLUMN tenant_settings.numbering_mode IS
  'gap_allowed: شماره‌ها پس از حذف ثابت می‌مانند (استاندارد). compact: فشرده‌سازی خودکار.';

COMMENT ON COLUMN journal_entries.deleted_at IS
  'مهر زمانی حذف نرم. اگر NULL باشد، سند فعال است. سندهای حذف‌شده در همه گزارش‌ها فیلتر می‌شوند.';
