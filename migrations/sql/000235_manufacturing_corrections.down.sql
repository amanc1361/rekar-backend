DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:order:correct');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:order:correct');
DELETE FROM permissions WHERE code='prd:order:correct';
