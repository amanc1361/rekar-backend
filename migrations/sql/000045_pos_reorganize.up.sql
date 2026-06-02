-- ════════════════════════════════════════════════════════════════════
-- Migration 000045: Reorganize POS permissions
-- ════════════════════════════════════════════════════════════════════
-- مدیریت POS از accounting به treasury منتقل می‌شود.
-- مسیر URL از /accounting/pos به /treasury/pos تغییر می‌کند.
-- ════════════════════════════════════════════════════════════════════

-- ۱) permissions جدید
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('treasury:pos:read',           'TREASURY', 'pos',        'read',    'مشاهده POS'),
  ('treasury:pos:device:manage',  'TREASURY', 'pos_device', 'manage',  'مدیریت دستگاه‌های POS'),
  ('treasury:pos:tx:manage',      'TREASURY', 'pos_tx',     'manage',  'ثبت/ویرایش تراکنش POS'),
  ('treasury:pos:tx:delete',      'TREASURY', 'pos_tx',     'delete',  'حذف تراکنش POS'),
  ('treasury:pos:settle',         'TREASURY', 'pos_settle', 'execute', 'اجرای تسویه POS')
ON CONFLICT (code) DO UPDATE
  SET description = EXCLUDED.description,
      module_code = EXCLUDED.module_code,
      resource    = EXCLUDED.resource,
      action      = EXCLUDED.action;

-- ۲) migrate role assignments
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, new_p.id
FROM role_permissions rp
JOIN permissions old_p ON old_p.id = rp.permission_id AND old_p.code LIKE 'acc:pos:%'
JOIN permissions new_p ON new_p.code = REPLACE(old_p.code, 'acc:pos:', 'treasury:pos:')
ON CONFLICT DO NOTHING;

-- ۳) حذف assignments قدیمی
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'acc:pos:%');

-- ۴) حذف permissions قدیمی
DELETE FROM permissions WHERE code LIKE 'acc:pos:%';
