DROP INDEX IF EXISTS idx_tenant_subs_expiry;
DROP TABLE IF EXISTS tenant_limits;
DROP TABLE IF EXISTS module_dependencies;
ALTER TABLE tenant_subscriptions
    DROP COLUMN IF EXISTS note,
    DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS auto_renew,
    DROP COLUMN IF EXISTS is_trial,
    DROP COLUMN IF EXISTS support_until,
    DROP COLUMN IF EXISTS billing_period;
DROP TABLE IF EXISTS billing_periods;
DROP TABLE IF EXISTS module_prices;
