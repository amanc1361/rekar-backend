-- ════════════════════════════════════════════════════════════════════
-- Migration 000044 DOWN
-- ════════════════════════════════════════════════════════════════════

-- بازگردانی permission‌های قدیمی acc:cheque:*
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:cheque:read',    'ACC', 'cheque', 'read',    'مشاهده چک‌ها'),
  ('acc:cheque:manage',  'ACC', 'cheque', 'manage',  'ثبت و ویرایش چک‌ها'),
  ('acc:cheque:operate', 'ACC', 'cheque', 'operate', 'انجام عملیات روی چک'),
  ('acc:cheque:delete',  'ACC', 'cheque', 'delete',  'حذف چک')
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('treasury:cheque:create', 'TREASURY', 'cheque', 'create', 'ثبت چک'),
  ('treasury:cheque:update', 'TREASURY', 'cheque', 'update', 'ویرایش چک')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, new_p.id
FROM role_permissions rp
JOIN permissions old_p ON old_p.id = rp.permission_id AND old_p.code LIKE 'treasury:cheque:%'
  AND old_p.code NOT IN ('treasury:cheque:create', 'treasury:cheque:update')
JOIN permissions new_p ON new_p.code = REPLACE(old_p.code, 'treasury:cheque:', 'acc:cheque:')
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions
  WHERE code LIKE 'treasury:cheque:%'
    AND code NOT IN ('treasury:cheque:create', 'treasury:cheque:update')
);

DELETE FROM permissions
WHERE code LIKE 'treasury:cheque:%'
  AND code NOT IN ('treasury:cheque:create', 'treasury:cheque:update');
