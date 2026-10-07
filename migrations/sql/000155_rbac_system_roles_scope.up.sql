-- 000155_rbac_system_roles_scope
--
-- بازتعریف دامنه‌ی نقش‌های سیستمی (هم‌سو با منو: ماژولی دیده می‌شود که دست‌کم یک مجوز از آن باشد):
--   • حسابدار: فقط و کامل حسابداری (+ تیکت پایه). پیش‌تر از حسابداری ناقص بود ولی حقوق، دارایی ثابت، انبار و فروش را
--     می‌دید — نقش حسابدار نباید ماژول‌های دیگر را ببیند (هر ماژول تازه هم به حسابدار داده نمی‌شود).
--   • مدیر: همه‌ی مجوزهای شرکت (پیش‌تر در حقوق، تولید، سامانه‌ی مالیاتی و پشتیبان‌گیری ناقص بود).
--   • مجوزهای پنل مدیریت پلتفرم (ماژول ADMIN) هرگز به نقش یا عضو شرکت داده نمی‌شوند؛ هرچه هست حذف می‌شود.

DELETE FROM role_permissions rp USING roles r, permissions p
 WHERE rp.role_id = r.id AND rp.permission_id = p.id AND r.is_system AND r.name = 'accountant'
   AND COALESCE(p.module_code, '') NOT IN ('ACC', 'TICKET');
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.module_code = 'ACC'
 WHERE r.is_system AND r.name = 'accountant'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON COALESCE(p.module_code, '') <> 'ADMIN'
 WHERE r.is_system AND r.name = 'admin'
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions rp USING permissions p
 WHERE rp.permission_id = p.id AND p.module_code = 'ADMIN';
DELETE FROM user_permissions up USING permissions p
 WHERE up.permission_id = p.id AND p.module_code = 'ADMIN';
