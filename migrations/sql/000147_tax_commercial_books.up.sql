-- 000147_tax_commercial_books
--
-- سامانه مالیاتی: «گزارش فصلی و اظهارنامه» کامل حذف می‌شود (منو/صفحه/API از پیش برداشته شد؛ اینجا زیرمجموعه‌ی
-- کاتالوگ و تنظیمات دستی شرکت‌ها برای آن). «گزارش دفاتر تجاری» (دفتر روزنامه در بازه‌ی تاریخ با خروجی Excel
-- قالب اداره‌ی مالیات) زیرمجموعه و دسترسی خودش را می‌گیرد.

DELETE FROM tenant_module_overrides WHERE feature_code = 'tax.seasonal_report';
DELETE FROM module_features WHERE feature_code = 'tax.seasonal_report';

INSERT INTO module_features (module_code, feature_code, name, description, sort_order, is_active)
SELECT 'MOADIAN', 'tax.commercial_books', 'گزارش دفاتر تجاری', 'دفتر روزنامه در بازه‌ی تاریخ با خروجی Excel قالب اداره‌ی مالیات', 3, TRUE
WHERE NOT EXISTS (SELECT 1 FROM module_features WHERE feature_code = 'tax.commercial_books');

UPDATE modules SET description = 'سامانه مودیان (صف و ارسال صورتحساب) و گزارش دفاتر تجاری' WHERE code = 'MOADIAN';

-- دسترسی: داده‌ی حسابداری است؛ نقش‌هایی که گزارش‌های حسابداری را می‌بینند دسترسی را دارند
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'tax:books:read', 'MOADIAN', 'books', 'read', 'گزارش دفاتر تجاری (دفتر روزنامه با خروجی Excel قالب اداره‌ی مالیات)')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id FROM role_permissions rp
  JOIN permissions p ON p.id = rp.permission_id AND p.code = 'acc:report:read'
  CROSS JOIN (SELECT id FROM permissions WHERE code = 'tax:books:read') np
ON CONFLICT DO NOTHING;
