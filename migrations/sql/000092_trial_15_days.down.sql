-- 000092_trial_15_days (down) — بازگشت به ۱۴ روز (پایه) و ۳۰ روز (ماژول‌ها)
CREATE OR REPLACE FUNCTION create_trial_subscription()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO subscriptions (tenant_id, status, trial_starts_at, trial_ends_at, has_used_trial)
    VALUES (NEW.id, 'trial', NOW(), NOW() + INTERVAL '14 days', TRUE);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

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
