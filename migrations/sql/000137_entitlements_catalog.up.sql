-- 000137_entitlements_catalog
--
-- کاتالوگ «ماژول‌ها و قابلیت‌ها»ی پنل مدیریت مطابق ساختار تازه: زیرمجموعه‌ی هر ماژول = دقیقاً گزینه‌های
-- منوی همان ماژول (به همان ترتیب). زیرمجموعه‌هایی که دیگر منو/صفحه ندارند حذف می‌شوند (با تنظیمات دستی‌شان)؛
-- گزینه‌های تازه زیرمجموعه می‌گیرند تا پنل مدیریت بتواند برای همه یا هر شرکت روشن/خاموششان کند.

-- ── زیرمجموعه‌های بی‌منو ──
DELETE FROM tenant_module_overrides WHERE feature_code IN (
    'acc.floating_subs', 'acc.projects', 'acc.adjusting', 'acc.bank', 'acc.fx', 'acc.numbering',
    'inv.dashboard', 'inv.categories', 'inv.warehouses', 'inv.stock', 'inv.import',
    'prd.costing', 'tkt.referral', 'tkt.internal', 'tkt.sla');
DELETE FROM module_features WHERE feature_code IN (
    'acc.floating_subs', 'acc.projects', 'acc.adjusting', 'acc.bank', 'acc.fx', 'acc.numbering',
    'inv.dashboard', 'inv.categories', 'inv.warehouses', 'inv.stock', 'inv.import',
    'prd.costing', 'tkt.referral', 'tkt.internal', 'tkt.sla');

-- ── زیرمجموعه‌های تازه ──
INSERT INTO module_features (module_code, feature_code, name, description, sort_order, is_active)
SELECT x.m, x.f, x.n, x.d, 0, TRUE FROM (VALUES
    ('ACC',     'acc.posting',         'حساب‌های سند خودکار',      'حساب‌های اسناد خودکار ماژول‌ها برای این شرکت'),
    ('INV',     'inv.setup',           'تعاریف اولیه',             'انبارها، واحدها، دسته‌بندی‌ها و ویژگی‌های کالا'),
    ('SAL',     'sal.services',        'فهرست خدمات',              'خدمات قابل خرید و فروش'),
    ('MOADIAN', 'tax.moadian',         'سامانه مودیان مالیاتی',    'صف صورتحساب‌ها، ارسال گروهی و استعلام'),
    ('MOADIAN', 'tax.settings',        'تنظیمات سامانه مودیان',    'حافظه‌ی مالیاتی، کلید و شناسه‌ها'),
    ('MOADIAN', 'tax.seasonal_report', 'گزارش فصلی و اظهارنامه',   'گزارش خرید و فروش و اظهارنامه‌ی ارزش افزوده')) AS x(m, f, n, d)
WHERE NOT EXISTS (SELECT 1 FROM module_features WHERE feature_code = x.f);

-- ── ترتیب = ترتیب منو ──
UPDATE module_features mf SET sort_order = x.s
  FROM (VALUES
    ('acc.dashboard', 1), ('acc.coa', 2), ('acc.journal', 3), ('acc.reports', 4), ('acc.templates', 5), ('acc.recurring', 6),
    ('acc.cost_centers', 7), ('acc.currencies', 8), ('acc.budgets', 9), ('acc.import', 10), ('acc.posting', 11), ('acc.fiscal_year', 12),
    ('inv.products', 1), ('inv.documents', 2), ('inv.reports', 3), ('inv.stock_counts', 4), ('inv.setup', 5), ('inv.settings', 6),
    ('sal.dashboard', 1), ('sal.invoices', 2), ('sal.reports', 3), ('sal.customers', 4), ('sal.services', 5), ('sal.pricing', 6),
    ('sal.agents', 7), ('sal.settings', 8),
    ('tax.moadian', 1), ('tax.settings', 2), ('tax.seasonal_report', 3),
    ('tkt.tickets', 1), ('tkt.reports', 2), ('tkt.settings', 3)) AS x(f, s)
 WHERE mf.feature_code = x.f;

-- ── شرح ماژول‌ها مطابق امکانات فعلی ──
UPDATE modules SET name = 'فروشگاه',
       description = 'فاکتور خرید و فروش، پیش‌فاکتور، برگشت‌ها، طرف حساب‌ها، خدمات و گزارش‌های فروشگاه'
 WHERE code = 'SAL';
UPDATE modules SET name = 'سامانه مالیاتی', description = 'سامانه مودیان (صف و ارسال صورتحساب)، گزارش فصلی و اظهارنامه‌ی ارزش افزوده'
 WHERE code = 'MOADIAN';
