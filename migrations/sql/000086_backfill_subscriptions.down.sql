DROP TRIGGER IF EXISTS trg_grant_core_modules ON tenants;
DROP FUNCTION IF EXISTS grant_core_modules_to_new_tenant();
DELETE FROM tenant_subscriptions
WHERE note IN ('اعطای خودکار هنگام راه‌اندازی قیمت‌گذاری ماژولی', 'دوره‌ی آزمایشی ۳۰ روزه');
