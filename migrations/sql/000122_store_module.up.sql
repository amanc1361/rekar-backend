-- 000122_store_module
--
-- ماژول «فروش» ← «فروشگاه»؛ خرید، فروش، طرف حساب‌ها، خدمات و … در فروشگاه تجمیع می‌شوند.
-- ماژول فروختنی و فعال SAL است (اشتراک‌ها و دسترسی منو روی آن). ردیف‌های قدیمیِ
-- غیرفعال SALES («فروش») و PURCHASES («خرید») در SAL ادغام و حذف می‌شوند تا ویرایشگر
-- نقش‌ها و فهرست امکانات فقط یک گروه «فروشگاه» نشان دهند.

UPDATE modules SET name = 'فروشگاه', description = 'خرید، فروش، طرف حساب‌ها، خدمات، دریافت و پرداخت' WHERE code = 'SAL';

UPDATE permissions SET module_code = 'SAL' WHERE module_code IN ('SALES', 'PURCHASES');

-- امکانات (featureCode منو، مثل pur.invoices) زیر فروشگاه؛ امکان هم‌کد موجود در SAL دست نمی‌خورد
UPDATE module_features f SET module_code = 'SAL'
 WHERE f.module_code IN ('SALES', 'PURCHASES')
   AND NOT EXISTS (SELECT 1 FROM module_features x WHERE x.module_code = 'SAL' AND x.feature_code = f.feature_code);
DELETE FROM module_features WHERE module_code IN ('SALES', 'PURCHASES');

-- اشتراک‌ها و پیوندهای ماژول‌های حذف‌شده (ماژول غیرفعال بودند و دسترسی‌ای نمی‌دادند)
DELETE FROM tenant_subscriptions    WHERE module_code IN ('SALES', 'PURCHASES');
DELETE FROM plan_modules            WHERE module_code IN ('SALES', 'PURCHASES');
DELETE FROM tenant_module_overrides WHERE module_code IN ('SALES', 'PURCHASES');
DELETE FROM module_dependencies     WHERE module_code IN ('SALES', 'PURCHASES') OR requires IN ('SALES', 'PURCHASES');
DELETE FROM module_prices           WHERE module_code IN ('SALES', 'PURCHASES');

DELETE FROM modules WHERE code IN ('SALES', 'PURCHASES');
