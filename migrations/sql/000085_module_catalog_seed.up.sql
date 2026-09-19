-- 000085_module_catalog_seed
-- تکمیل کاتالوگ ماژول‌ها + قیمت‌ها + وابستگی‌ها.
--
-- ماژول‌های جاافتاده اضافه می‌شوند: خرید، دارایی ثابت، صندوق فروشگاهی،
-- فروشگاه آنلاین. قیمت‌ها صفر گذاشته می‌شوند تا مدیر در پنل وارد کند —
-- قیمت واقعی تصمیم کسب‌وکاری است نه فنی.

-- کد ماژول = پیشوند featureCode در فرانت (acc/inv/sal/pur/prd/pay/fa/tre/sto)
-- تا کنترل دسترسی منو بدون نگاشت اضافه کار کند.
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
    ('FA', 'دارایی ثابت',     'اموال، استهلاک، اسقاط',                     8,  TRUE),
    ('TRE','خزانه‌داری',       'صندوق، بانک، چک، مغایرت بانکی',            9,  TRUE),
    ('STO','فروشگاه و صندوق', 'صندوق فروشگاهی، سایت فروش، درگاه پرداخت',  10, TRUE)
ON CONFLICT (code) DO NOTHING;

-- ── قیمت‌ها ───────────────────────────────────────────────────────
-- is_core=TRUE یعنی اجباری و غیرقابل حذف از سبد.
-- حسابداری و صندوق/بانک هسته‌اند: همه‌ی ماژول‌ها به آن‌ها وابسته‌اند.
INSERT INTO module_prices (module_code, monthly_price, lifetime_price, annual_support_fee, is_core, is_purchasable) VALUES
    ('ACC', 0, 0, 0, TRUE,  TRUE),
    ('TRE', 0, 0, 0, TRUE,  TRUE),
    ('INV', 0, 0, 0, FALSE, TRUE),
    ('SAL', 0, 0, 0, FALSE, TRUE),
    ('STO', 0, 0, 0, FALSE, TRUE),
    ('PRD', 0, 0, 0, FALSE, TRUE),
    ('PAY', 0, 0, 0, FALSE, TRUE),
    ('FA',  0, 0, 0, FALSE, TRUE)
ON CONFLICT (module_code) DO NOTHING;
-- CSH ماژول قدیمی «صندوق و بانک» است؛ TRE جایگزینش شده ولی برای
-- سازگاری با داده‌ی موجود حذف نمی‌شود.
UPDATE modules SET is_active = FALSE WHERE code = 'CSH';

-- خرید و فروش یک ماژول‌اند: کسی که می‌فروشد معمولاً می‌خرد، و برگشت از
-- خرید هم به منطق فروش وابسته است. جدا کردنشان فروش را پیچیده می‌کرد
-- بدون اینکه ارزشی برای مشتری داشته باشد.
UPDATE modules
   SET name = 'خرید و فروش',
       description = 'فاکتور فروش و خرید، مشتریان و تأمین‌کنندگان، برگشت‌ها، وصول'
 WHERE code = 'SAL';
UPDATE modules SET is_active = FALSE WHERE code = 'PUR';

-- ── وابستگی‌ها ────────────────────────────────────────────────────
-- از روی importهای واقعی کد استخراج شده، نه حدس:
--   sales/inventory/purchases/... → accounting
--   purchases → sales  (برگشت از خرید از منطق فروش استفاده می‌کند)
--   storefront → inventory
INSERT INTO module_dependencies (module_code, requires) VALUES
    ('INV','ACC'),
    ('SAL','ACC'), ('SAL','INV'),
    ('STO','SAL'),
    ('PRD','ACC'), ('PRD','INV'),
    ('PAY','ACC'),
    ('FA', 'ACC')
ON CONFLICT DO NOTHING;
