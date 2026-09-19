-- 000090_split_shop_and_pos
-- جداسازی فروشگاه آنلاین از صندوق فروشگاهی + حذف پلن‌های قدیمی.
--
-- دلیل جداسازی: خیلی از فروشگاه‌ها فقط صندوق می‌خواهند بدون سایت، و
-- بعضی فقط سایت دارند بدون صندوق حضوری. فروختن اجباری هر دو با هم،
-- مشتری را وادار می‌کرد چیزی بخرد که لازم ندارد.
--
-- STOREFRONT (کد موجود، چون sto.registers و sto.settings به آن وصل‌اند)
--   می‌ماند برای صندوق فروشگاهی.
-- SHOP (کد جدید) برای فروشگاه آنلاین.

-- ── ۱. ماژول جدید فروشگاه آنلاین ──────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
    ('SHOP','فروشگاه آنلاین','سایت فروش، سفارش آنلاین، درگاه پرداخت، روش ارسال', 11, TRUE)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name, description = EXCLUDED.description, is_active = TRUE;

UPDATE modules
   SET name = 'صندوق فروشگاهی',
       description = 'صندوق، شیفت، بارکد، فروش آفلاین'
 WHERE code = 'STOREFRONT';

-- ── ۲. انتقال زیرمجموعه‌های مربوط به سایت ─────────────────────────
-- سفارش آنلاین، درگاه پرداخت و روش ارسال مال سایت‌اند؛
-- صندوق و تنظیماتش مال STOREFRONT می‌مانند.
UPDATE module_features SET module_code = 'SHOP'
 WHERE feature_code IN ('sto.orders','sto.gateways','sto.shipping');

-- ── ۳. قیمت و وابستگی ─────────────────────────────────────────────
INSERT INTO module_prices (module_code, monthly_price, lifetime_price, annual_support_fee, is_core, is_purchasable)
VALUES ('SHOP', 0, 0, 0, FALSE, TRUE)
ON CONFLICT (module_code) DO UPDATE SET is_purchasable = TRUE, is_core = FALSE;

INSERT INTO module_dependencies (module_code, requires) VALUES ('SHOP','SAL')
ON CONFLICT DO NOTHING;

-- ── ۴. مستأجرهای موجود هر دو را می‌گیرند ──────────────────────────
INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, note)
SELECT t.id, 'SHOP', 'lifetime', NOW(), NULL, TRUE, 'جداسازی فروشگاه آنلاین از صندوق'
FROM tenants t
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_subscriptions ts
    WHERE ts.tenant_id = t.id AND ts.module_code = 'SHOP' AND ts.is_active = TRUE
);

-- ── ۵. حذف پلن‌های قدیمی ──────────────────────────────────────────
-- مدل فروش ماژولی است، نه بسته‌ای. این پلن‌ها داده‌ی آزمایشی بودند و
-- هیچ مشتری‌ای رویشان نیست. نگه داشتنشان فقط دو سیستم موازی می‌ساخت.
-- پرداخت‌های مربوط به پلن‌های قدیمی: plan_id خالی می‌شود تا تاریخچه‌ی
-- مالی بماند ولی ارجاع نشکند. پرداخت‌های ماژولی module_cart دارند و
-- دست‌نخورده می‌مانند.
UPDATE subscription_payments SET plan_id = NULL WHERE plan_id IS NOT NULL;

DELETE FROM subscriptions;
DELETE FROM subscription_plans;
DELETE FROM plan_modules;
DELETE FROM plans;
