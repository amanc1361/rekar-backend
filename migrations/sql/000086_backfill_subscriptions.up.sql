-- 000086_backfill_subscriptions
-- اعطای اشتراک به مستأجرهای موجود.
--
-- چرا لازم است: از این migration به بعد، routeها با RequireModule
-- محافظت می‌شوند. اگر مستأجرهای فعلی اشتراکی نداشته باشند، همه‌ی
-- endpointها ۴۰۳ می‌دهند و سیستم عملاً قفل می‌شود.
--
-- پس به هر مستأجر موجود، اشتراک همه‌ی ماژول‌های فعال داده می‌شود با
-- انقضای NULL (نامحدود). مدیر پلتفرم بعداً می‌تواند محدودش کند.

INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, note)
SELECT t.id, m.code, 'lifetime', NOW(), NULL, TRUE,
       'اعطای خودکار هنگام راه‌اندازی قیمت‌گذاری ماژولی'
FROM tenants t
CROSS JOIN modules m
WHERE m.is_active = TRUE
  AND NOT EXISTS (
      SELECT 1 FROM tenant_subscriptions ts
      WHERE ts.tenant_id = t.id AND ts.module_code = m.code
  );

-- تریگر: مستأجر تازه‌ساخته‌شده هم ماژول‌های هسته را بگیرد تا از همان
-- لحظه‌ی ثبت‌نام بتواند کار کند. بدون این، کاربر جدید با سیستم قفل
-- روبه‌رو می‌شود و ثبت‌نام بی‌معنا می‌شود.
CREATE OR REPLACE FUNCTION grant_core_modules_to_new_tenant()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, is_trial, note)
    SELECT NEW.id, mp.module_code, 'trial', NOW(), NOW() + INTERVAL '30 days', TRUE, TRUE,
           'دوره‌ی آزمایشی ۳۰ روزه'
    FROM module_prices mp
    JOIN modules m ON m.code = mp.module_code AND m.is_active = TRUE
    WHERE mp.is_purchasable = TRUE
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_grant_core_modules ON tenants;
CREATE TRIGGER trg_grant_core_modules
    AFTER INSERT ON tenants
    FOR EACH ROW EXECUTE FUNCTION grant_core_modules_to_new_tenant();

COMMENT ON FUNCTION grant_core_modules_to_new_tenant() IS
    'مستأجر جدید با دوره‌ی آزمایشی ۳۰ روزه‌ی همه‌ی ماژول‌ها شروع می‌کند';
