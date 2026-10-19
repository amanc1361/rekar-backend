-- 000153_rbac_roles_and_invite_roles
-- نقش کاربر هنگام ساخت/دعوت اجباری است: دعوت‌نامه نقش‌ها را نگه می‌دارد و پس از پذیرش اختصاص می‌دهد.
-- سه نقش آماده‌ی تازه (سیستمی، برای همه‌ی شرکت‌ها): انباردار، فروشنده، صندوق‌دار.

ALTER TABLE tenant_invitations ADD COLUMN IF NOT EXISTS role_ids UUID[] NOT NULL DEFAULT '{}';

INSERT INTO roles (id, tenant_id, name, description, is_system) VALUES
  ('00000000-0000-0000-0000-000000000006', NULL, 'warehouse_keeper', 'انباردار — کالا، موجودی و اسناد انبار (رسید و حواله)', TRUE),
  ('00000000-0000-0000-0000-000000000007', NULL, 'seller',           'فروشنده — طرف حساب، پیش‌فاکتور و فاکتور فروش', TRUE),
  ('00000000-0000-0000-0000-000000000008', NULL, 'cashier',          'صندوق‌دار — قبض دریافت/پرداخت و صندوق فروشگاهی', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT x.role_id::uuid, p.id
  FROM (VALUES
    ('00000000-0000-0000-0000-000000000006', ARRAY[
      'inv:product:read', 'inv:category:read', 'inv:warehouse:read', 'inv:stock:read', 'inv:report:read',
      'inv:document:read', 'inv:document:create', 'inv:document:update', 'inv:document:confirm',
      'inv:receipt:read', 'inv:receipt:create', 'inv:receipt:confirm', 'inv:issue:read', 'inv:issue:create', 'inv:issue:confirm',
      'ticketing:ticket:read', 'ticketing:ticket:create', 'ticketing:ticket:reply']),
    ('00000000-0000-0000-0000-000000000007', ARRAY[
      'store:party:read', 'store:party:create', 'store:party:update',
      'store:sale:read', 'store:sale:create', 'store:sale:update',
      'store:proforma:read', 'store:proforma:create', 'store:proforma:update', 'store:proforma:convert',
      'store:service:read', 'inv:product:read', 'inv:stock:read',
      'ticketing:ticket:read', 'ticketing:ticket:create', 'ticketing:ticket:reply']),
    ('00000000-0000-0000-0000-000000000008', ARRAY[
      'treasury:read', 'treasury:receipt:create', 'treasury:payment:create', 'treasury:report:read',
      'store:party:read', 'store:sale:read', 'store:sale:create',
      'store:cashier:read', 'store:session:read', 'store:session:close',
      'ticketing:ticket:read', 'ticketing:ticket:create', 'ticketing:ticket:reply'])
  ) AS x(role_id, codes)
  JOIN permissions p ON p.code = ANY(x.codes)
ON CONFLICT DO NOTHING;
