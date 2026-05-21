BEGIN;

-- ── System Roles (tenant_id = NULL) ───────────────────────────────
-- این نقش‌ها سراسری هستند و نمی‌توانند ویرایش یا حذف شوند

INSERT INTO roles (id, tenant_id, name, description, is_system) VALUES
    ('00000000-0000-0000-0000-000000000001', NULL, 'owner',      'مالک شرکت — دسترسی کامل به همه چیز',           true),
    ('00000000-0000-0000-0000-000000000002', NULL, 'admin',      'مدیر — مدیریت کاربران و تنظیمات',               true),
    ('00000000-0000-0000-0000-000000000003', NULL, 'accountant', 'حسابدار — کار با اسناد و گزارش‌ها',             true),
    ('00000000-0000-0000-0000-000000000004', NULL, 'viewer',     'بیننده — فقط مشاهده، بدون امکان ویرایش',         true),
    ('00000000-0000-0000-0000-000000000005', NULL, 'member',     'عضو — حداقل دسترسی پایه (پیش‌فرض هنگام invite)', true);

-- ── Owner: همه permissions ────────────────────────────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions;

-- ── Admin: همه به‌جز approve های حساس و delete ──────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE action NOT IN ('delete', 'approve');

-- ── Accountant: حسابداری + گزارش‌ها ──────────────────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE module_code IN ('ACC', 'CSH')
   OR (module_code IN ('SAL', 'INV', 'PAY') AND action IN ('read', 'view'));

-- ── Viewer: فقط read و view ──────────────────────────────────────
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000004', id FROM permissions
WHERE action IN ('read', 'view');

-- ── Member: هیچ permission پیش‌فرض ندارد ─────────────────────────
-- نقش پایه — owner باید بعداً نقش‌های لازم را اضافه کند

COMMIT;
