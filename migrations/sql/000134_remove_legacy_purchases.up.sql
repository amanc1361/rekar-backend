-- 000134_remove_legacy_purchases
--
-- ماژول قدیمی خرید (اسناد خرید، پرداخت‌ها، تنظیمات) جای خود را به فاکتور خرید و برگشت از خرید
-- فروشگاه داده است و دیگر هیچ بخشی از آن استفاده نمی‌کند: جدول‌ها و دسترسی‌هایش حذف می‌شوند.
-- امکانات فروشگاه مطابق منوی تازه مرتب می‌شوند. (هسته‌ی قدیمی اسناد فروش می‌ماند: صندوق، فروشگاه
-- آنلاین، ویزیتور و تولید هنوز از آن استفاده می‌کنند.)

DROP TABLE IF EXISTS purchase_payment_allocations, purchase_payments, purchase_document_lines, purchase_documents, purchases_settings CASCADE;

DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'purchases:%');
DELETE FROM permissions WHERE code LIKE 'purchases:%';

DELETE FROM tenant_module_overrides WHERE feature_code IN ('pur.invoices', 'pur.payments', 'pur.reports', 'pur.settings', 'pur.suppliers',
    'sal.quotes', 'sal.orders', 'sal.payments', 'sal.moadian', 'sal.visits');
DELETE FROM module_features WHERE feature_code IN ('pur.invoices', 'pur.payments', 'pur.reports', 'pur.settings', 'pur.suppliers',
    'sal.quotes', 'sal.orders', 'sal.payments', 'sal.moadian', 'sal.visits');

UPDATE module_features SET name = x.name, sort_order = x.sort
  FROM (VALUES ('sal.dashboard', 'پیشخوان', 1), ('sal.invoices', 'مدیریت فاکتورها', 2), ('sal.reports', 'گزارش‌های فروشگاه', 3),
               ('sal.customers', 'طرف حساب‌ها', 4), ('sal.pricing', 'قیمت‌گذاری و تخفیفات دوره‌ای', 6), ('sal.agents', 'ویزیتور', 7),
               ('sal.settings', 'تنظیمات حسابداری', 8)) AS x(code, name, sort)
 WHERE module_features.feature_code = x.code;
