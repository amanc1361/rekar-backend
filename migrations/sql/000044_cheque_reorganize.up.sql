-- ════════════════════════════════════════════════════════════════════
-- Migration 000044: Reorganize cheque permissions
-- ════════════════════════════════════════════════════════════════════
-- مدیریت چک از accounting به treasury منتقل می‌شود.
-- نسخه‌ی قدیمی treasury cheque (ساده) با نسخه‌ی کاملتر (Endorse, Stats,
-- Calendar, Settings, ClearReceived/Issued جداگانه) جایگزین می‌شود.
--
-- مسیر URL از /accounting/cheques به /treasury/cheques تغییر می‌کند.
-- permission code از acc:cheque:* به treasury:cheque:* تغییر می‌کند.
--
-- Schema reminder:
--   permissions(id, code, module_code, resource, action, description)
--   role_permissions(role_id, permission_id)
-- ════════════════════════════════════════════════════════════════════

-- ۱) permissions جدید treasury:cheque:* را اضافه کن (idempotent)
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('treasury:cheque:read',    'TREASURY', 'cheque', 'read',    'مشاهده چک‌ها'),
  ('treasury:cheque:manage',  'TREASURY', 'cheque', 'manage',  'ثبت و ویرایش چک‌ها'),
  ('treasury:cheque:operate', 'TREASURY', 'cheque', 'operate', 'انجام عملیات روی چک (وصول، برگشت، ظهرنویسی)'),
  ('treasury:cheque:delete',  'TREASURY', 'cheque', 'delete',  'حذف چک')
ON CONFLICT (code) DO UPDATE
  SET description = EXCLUDED.description,
      module_code = EXCLUDED.module_code,
      resource    = EXCLUDED.resource,
      action      = EXCLUDED.action;

-- ۲) migrate role assignments: هر نقشی که acc:cheque:* داشت معادل treasury:cheque:* بگیرد
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, new_p.id
FROM role_permissions rp
JOIN permissions old_p ON old_p.id = rp.permission_id AND old_p.code LIKE 'acc:cheque:%'
JOIN permissions new_p ON new_p.code = REPLACE(old_p.code, 'acc:cheque:', 'treasury:cheque:')
ON CONFLICT DO NOTHING;

-- ۳) حذف assignments قدیمی acc:cheque:*
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'acc:cheque:%');

-- ۴) حذف permissions قدیمی acc:cheque:*
DELETE FROM permissions WHERE code LIKE 'acc:cheque:%';

-- ۵) حذف permissions نسخه‌ی قبلی treasury (create/update/change_status)
DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'treasury:cheque:create',
    'treasury:cheque:update',
    'treasury:cheque:change_status'
  )
);
DELETE FROM permissions WHERE code IN (
  'treasury:cheque:create',
  'treasury:cheque:update',
  'treasury:cheque:change_status'
);
