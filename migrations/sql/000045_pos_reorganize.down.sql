-- ════════════════════════════════════════════════════════════════════
-- Migration 000045 DOWN
-- ════════════════════════════════════════════════════════════════════

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:pos:read',          'POS', 'pos',        'read',    'مشاهده POS'),
  ('acc:pos:device:manage', 'POS', 'pos_device', 'manage',  'مدیریت دستگاه‌های POS'),
  ('acc:pos:tx:manage',     'POS', 'pos_tx',     'manage',  'ثبت/ویرایش تراکنش POS'),
  ('acc:pos:tx:delete',     'POS', 'pos_tx',     'delete',  'حذف تراکنش POS'),
  ('acc:pos:settle',        'POS', 'pos_settle', 'execute', 'اجرای تسویه POS')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, new_p.id
FROM role_permissions rp
JOIN permissions old_p ON old_p.id = rp.permission_id AND old_p.code LIKE 'treasury:pos:%'
JOIN permissions new_p ON new_p.code = REPLACE(old_p.code, 'treasury:pos:', 'acc:pos:')
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'treasury:pos:%');

DELETE FROM permissions WHERE code LIKE 'treasury:pos:%';
