-- ════════════════════════════════════════════════════════════════════
-- Migration 000012: Normalize all permissions across modules
-- — یکپارچه‌سازی نام permissions به یک convention واحد
-- — حذف permissions تکراری/قدیمی
-- — افزودن permissions غایب
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────
-- Module records required by the normalized permissions below
-- ──────────────────────────────────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('TENANT', 'مدیریت شرکت', 'تنظیمات شرکت، اعضا، نقش‌ها و دسترسی‌ها', 0, TRUE)
ON CONFLICT (code) DO NOTHING;

-- ──────────────────────────────────────────────────────────────
-- پاک‌سازی permissions قدیمی که با convention جدید ناسازگارند
-- ──────────────────────────────────────────────────────────────
DELETE FROM permissions WHERE code IN (
  'acc:report:view', 'acc:report:export',
  'inv:report:view', 'inv:receipt:approve', 'inv:issue:approve'
);

-- ──────────────────────────────────────────────────────────────
-- Tenant Management permissions
-- ──────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('tenant:settings:read',   'TENANT', 'settings', 'read',   'مشاهده تنظیمات شرکت'),
  ('tenant:settings:update', 'TENANT', 'settings', 'update', 'ویرایش تنظیمات شرکت'),
  ('tenant:member:read',     'TENANT', 'member',   'read',   'مشاهده اعضای شرکت'),
  ('tenant:member:invite',   'TENANT', 'member',   'invite', 'دعوت عضو جدید'),
  ('tenant:member:update',   'TENANT', 'member',   'update', 'ویرایش عضو'),
  ('tenant:member:remove',   'TENANT', 'member',   'remove', 'حذف عضو'),
  ('tenant:role:read',       'TENANT', 'role',     'read',   'مشاهده نقش‌ها'),
  ('tenant:role:create',     'TENANT', 'role',     'create', 'ایجاد نقش'),
  ('tenant:role:update',     'TENANT', 'role',     'update', 'ویرایش نقش'),
  ('tenant:role:delete',     'TENANT', 'role',     'delete', 'حذف نقش'),
  ('tenant:role:assign',     'TENANT', 'role',     'assign', 'اختصاص نقش به عضو'),
  ('tenant:permission:manage','TENANT','permission','manage','مدیریت دسترسی‌های مستقیم اعضا')
ON CONFLICT (code) DO NOTHING;

-- ──────────────────────────────────────────────────────────────
-- Accounting permissions (تکمیل)
-- ──────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:journal:promote',     'ACC', 'journal',     'promote', 'ارتقای سند به موقت'),
  ('acc:journal:post',        'ACC', 'journal',     'post',    'قطعی‌سازی سند'),
  ('acc:journal:void',        'ACC', 'journal',     'void',    'ابطال سند'),
  ('acc:fiscal_year:read',    'ACC', 'fiscal_year', 'read',    'مشاهده سال مالی'),
  ('acc:fiscal_year:create',  'ACC', 'fiscal_year', 'create',  'ایجاد سال مالی'),
  ('acc:fiscal_year:update',  'ACC', 'fiscal_year', 'update',  'ویرایش سال مالی'),
  ('acc:fiscal_year:delete',  'ACC', 'fiscal_year', 'delete',  'حذف سال مالی'),
  ('acc:fiscal_year:close',   'ACC', 'fiscal_year', 'close',   'بستن سال مالی'),
  ('acc:report:read',         'ACC', 'report',      'read',    'مشاهده گزارش‌ها')
ON CONFLICT (code) DO NOTHING;

-- ──────────────────────────────────────────────────────────────
-- Inventory permissions (تکمیل)
-- ──────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('inv:category:read',    'INV', 'category',  'read',    'مشاهده دسته‌ها'),
  ('inv:category:create',  'INV', 'category',  'create',  'ایجاد دسته'),
  ('inv:category:update',  'INV', 'category',  'update',  'ویرایش دسته'),
  ('inv:category:delete',  'INV', 'category',  'delete',  'حذف دسته'),
  ('inv:warehouse:read',   'INV', 'warehouse', 'read',    'مشاهده انبارها'),
  ('inv:warehouse:create', 'INV', 'warehouse', 'create',  'ایجاد انبار'),
  ('inv:warehouse:update', 'INV', 'warehouse', 'update',  'ویرایش انبار'),
  ('inv:warehouse:delete', 'INV', 'warehouse', 'delete',  'حذف انبار'),
  ('inv:document:read',    'INV', 'document',  'read',    'مشاهده اسناد انبار'),
  ('inv:document:create',  'INV', 'document',  'create',  'ایجاد سند انبار'),
  ('inv:document:update',  'INV', 'document',  'update',  'ویرایش سند انبار'),
  ('inv:document:delete',  'INV', 'document',  'delete',  'حذف سند انبار'),
  ('inv:document:confirm', 'INV', 'document',  'confirm', 'تأیید سند انبار'),
  ('inv:document:void',    'INV', 'document',  'void',    'ابطال سند انبار'),
  ('inv:stock:read',       'INV', 'stock',     'read',    'مشاهده موجودی'),
  ('inv:report:read',      'INV', 'report',    'read',    'مشاهده گزارش‌های انبار'),
  ('inv:settings:read',    'INV', 'settings',  'read',    'مشاهده تنظیمات انبار'),
  ('inv:settings:update',  'INV', 'settings',  'update',  'ویرایش تنظیمات انبار')
ON CONFLICT (code) DO NOTHING;

-- ──────────────────────────────────────────────────────────────
-- Sales permissions (تکمیل)
-- ──────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('sales:invoice:read',     'SALES', 'invoice',  'read',    'مشاهده اسناد فروش'),
  ('sales:invoice:create',   'SALES', 'invoice',  'create',  'ایجاد سند فروش'),
  ('sales:invoice:update',   'SALES', 'invoice',  'update',  'ویرایش سند فروش'),
  ('sales:invoice:delete',   'SALES', 'invoice',  'delete',  'حذف سند فروش'),
  ('sales:invoice:confirm',  'SALES', 'invoice',  'confirm', 'تأیید سند فروش'),
  ('sales:invoice:void',     'SALES', 'invoice',  'void',    'ابطال سند فروش'),
  ('sales:payment:read',     'SALES', 'payment',  'read',    'مشاهده دریافت‌ها'),
  ('sales:payment:create',   'SALES', 'payment',  'create',  'ثبت دریافت'),
  ('sales:payment:void',     'SALES', 'payment',  'void',    'ابطال دریافت'),
  ('sales:settings:read',    'SALES', 'settings', 'read',    'مشاهده تنظیمات فروش'),
  ('sales:settings:update',  'SALES', 'settings', 'update',  'ویرایش تنظیمات فروش'),
  ('sales:report:read',      'SALES', 'report',   'read',    'مشاهده گزارش‌های فروش')
ON CONFLICT (code) DO NOTHING;

-- ──────────────────────────────────────────────────────────────
-- اختصاص همه permissions به system role: admin
-- (تا تست راحت‌تر باشد)
-- ──────────────────────────────────────────────────────────────
DELETE FROM role_permissions WHERE role_id IN (
  SELECT id FROM roles WHERE is_system = TRUE AND name = 'admin'
);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin';

-- ──────────────────────────────────────────────────────────────
-- اختصاص permission های مشاهده + گزارش به نقش 'viewer'
-- ──────────────────────────────────────────────────────────────
DELETE FROM role_permissions WHERE role_id IN (
  SELECT id FROM roles WHERE is_system = TRUE AND name = 'viewer'
);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'viewer'
  AND (p.action IN ('read') OR p.action LIKE '%read%');
