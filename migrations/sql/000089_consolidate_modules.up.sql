-- 000089_consolidate_modules
-- یکپارچه‌سازی کاتالوگ ماژول‌ها.
--
-- مسئله: ماژول‌ها در ۱۰ migration مختلف درج شده بودند، هر بار با
-- قرارداد نام‌گذاری متفاوت. نتیجه: یک مفهوم با دو یا سه کد —
-- SAL/SALES برای فروش، CSH/TRE/TREASURY برای خزانه،
-- POS/STO/STOREFRONT برای فروشگاه. صفحه‌ی قیمت‌گذاری همه را
-- نشان می‌داد و گیج‌کننده بود.
--
-- کد مرجع = کدی که module_features به آن وصل است، چون آن جدول
-- کنترل دسترسی زیرمجموعه‌ها را تعیین می‌کند و تغییرش پرهزینه است:
--   SAL        — خرید و فروش، شامل خزانه (sal.* + pur.* + tre.*)
--   PURCHASES  — زیرمجموعه‌ی SAL، جدا فروخته نمی‌شود
--   TREASURY   — زیرمجموعه‌ی SAL، جدا فروخته نمی‌شود
--   STOREFRONT — فروشگاه و صندوق (sto.*)
--   ACC INV PRD PAY FA — بدون تغییر
--
-- ماژول‌های زیرساختی (ADMIN, TENANT, SUBSCRIPTION, BACKUP, NOTIF,
-- MOADIAN) فروختنی نیستند: بخشی از خود سامانه‌اند، نه قابلیت خریدنی.

-- ── ۱. پاک‌کردن کدهای تکراری که من ساختم ──────────────────────────
DELETE FROM module_dependencies WHERE module_code IN ('STO','TRE','PUR') OR requires IN ('STO','TRE','PUR');
DELETE FROM module_prices       WHERE module_code IN ('STO','TRE','PUR','CSH','SALES','POS');
-- اشتراک‌های کدهای حذفی باید کامل پاک شوند، نه فقط غیرفعال: کلید
-- خارجی tenant_subscriptions → modules مانع حذف ماژول می‌شود.
-- این کدها هرگز فروخته نشده‌اند (فقط در همین دور ساخته شدند)، پس
-- پاک‌کردنشان تاریخچه‌ی واقعی را از بین نمی‌برد.
DELETE FROM tenant_subscriptions WHERE module_code IN ('STO','TRE','PUR');
UPDATE tenant_subscriptions SET is_active = FALSE WHERE module_code IN ('CSH','SALES','POS');
DELETE FROM modules WHERE code IN ('STO','TRE','PUR');
UPDATE modules SET is_active = FALSE WHERE code IN ('CSH','SALES','POS');

-- ── ۲. ماژول‌های فروختنی: نام و توضیح نهایی ───────────────────────
UPDATE modules SET name='حسابداری',       description='سرفصل‌ها، سند، دفاتر، تراز، سال مالی' WHERE code='ACC';
UPDATE modules SET name='انبارداری',      description='کالا، موجودی، کاردکس، انبارگردانی'     WHERE code='INV';
-- خرید، فروش، دریافت، پرداخت، صندوق و بانک یک ماژول‌اند: کسی که
-- فاکتور می‌زند و پول می‌گیرد، باید صندوقی که پول در آن می‌نشیند را
-- هم ببیند. جدا کردنشان فقط فروش را پیچیده می‌کرد.
UPDATE modules SET name='خرید و فروش',    description='فاکتور فروش و خرید، مشتریان و تأمین‌کنندگان، دریافت و پرداخت، صندوق و بانک، چک' WHERE code='SAL';
UPDATE modules SET name='فروشگاه و صندوق',description='صندوق فروشگاهی، سایت فروش، درگاه پرداخت' WHERE code='STOREFRONT';
UPDATE modules SET name='تولید',          description='فرمول ساخت، سفارش تولید، بهای تمام‌شده' WHERE code='PRD';
UPDATE modules SET name='حقوق و دستمزد',  description='پرسنل، فیش، بیمه، مالیات'              WHERE code='PAY';
UPDATE modules SET name='دارایی ثابت',    description='اموال، استهلاک، اسقاط'                 WHERE code='FA';
UPDATE modules SET is_active = TRUE
 WHERE code IN ('ACC','INV','SAL','STOREFRONT','PRD','PAY','FA');

-- خرید و خزانه جداگانه فروخته نمی‌شوند (زیرمجموعه‌ی خرید و فروش)
UPDATE modules SET is_active = FALSE WHERE code IN ('PURCHASES','TREASURY');

-- ── ۳. قیمت‌ها ────────────────────────────────────────────────────
DELETE FROM module_prices;
INSERT INTO module_prices (module_code, monthly_price, lifetime_price, annual_support_fee, is_core, is_purchasable) VALUES
    ('ACC',        0, 0, 0, TRUE,  TRUE),
    ('INV',        0, 0, 0, FALSE, TRUE),
    ('SAL',        0, 0, 0, FALSE, TRUE),
    ('STOREFRONT', 0, 0, 0, FALSE, TRUE),
    ('PRD',        0, 0, 0, FALSE, TRUE),
    ('PAY',        0, 0, 0, FALSE, TRUE),
    ('FA',         0, 0, 0, FALSE, TRUE);

-- ماژول‌های زیرساختی: فعال می‌مانند ولی در فهرست خرید نمی‌آیند
INSERT INTO module_prices (module_code, monthly_price, is_core, is_purchasable)
SELECT code, 0, TRUE, FALSE FROM modules
WHERE code IN ('ADMIN','TENANT','SUBSCRIPTION','BACKUP','NOTIF','MOADIAN','PURCHASES','TREASURY')
ON CONFLICT (module_code) DO UPDATE SET is_purchasable = FALSE, is_core = TRUE;

-- ── ۴. وابستگی‌ها ─────────────────────────────────────────────────
DELETE FROM module_dependencies;
INSERT INTO module_dependencies (module_code, requires) VALUES
    ('INV','ACC'),
    ('SAL','ACC'), ('SAL','INV'),
    ('STOREFRONT','SAL'),
    ('PRD','ACC'), ('PRD','INV'),
    ('PAY','ACC'),
    ('FA','ACC');

-- ── ۵. اشتراک مستأجرهای موجود روی کدهای درست ─────────────────────
INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, note)
SELECT t.id, m.code, 'lifetime', NOW(), NULL, TRUE, 'یکپارچه‌سازی کاتالوگ ماژول'
FROM tenants t
CROSS JOIN (SELECT unnest(ARRAY['ACC','INV','SAL','STOREFRONT','PRD','PAY','FA',
                                'ADMIN','TENANT','SUBSCRIPTION','BACKUP','NOTIF','MOADIAN',
                                'PURCHASES','TREASURY']) AS code) m
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_subscriptions ts
    WHERE ts.tenant_id = t.id AND ts.module_code = m.code AND ts.is_active = TRUE
);
