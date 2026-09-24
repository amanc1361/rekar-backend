-- 000092_trial_15_days
-- دوره‌ی رایگان برای شرکت‌های جدید: ۱۵ روز.
--
-- تا اینجا دو عدد متفاوت در کار بود: اشتراک پایه (جدول subscriptions، همان
-- که SubscriptionMW با ۴۰۲ اجرا می‌کند) ۱۴ روز می‌گرفت و اشتراک ماژول‌ها
-- (tenant_subscriptions) ۳۰ روز. هر دو یکی می‌شوند.
--
-- شرکت‌های موجود دست نمی‌خورند: کوتاه‌کردن دوره‌ای که قبلاً شروع شده، وعده‌ی
-- داده‌شده به مشتری را زیر پا می‌گذارد. فقط تابع تریگرها عوض می‌شود.

CREATE OR REPLACE FUNCTION create_trial_subscription()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO subscriptions (tenant_id, status, trial_starts_at, trial_ends_at, has_used_trial)
    VALUES (NEW.id, 'trial', NOW(), NOW() + INTERVAL '15 days', TRUE);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION grant_core_modules_to_new_tenant()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, is_trial, note)
    SELECT NEW.id, mp.module_code, 'trial', NOW(), NOW() + INTERVAL '15 days', TRUE, TRUE,
           'دوره‌ی آزمایشی ۱۵ روزه'
    FROM module_prices mp
    JOIN modules m ON m.code = mp.module_code AND m.is_active = TRUE
    WHERE mp.is_purchasable = TRUE
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

COMMENT ON FUNCTION grant_core_modules_to_new_tenant() IS
    'مستأجر جدید با دوره‌ی آزمایشی ۱۵ روزه‌ی همه‌ی ماژول‌ها شروع می‌کند';
