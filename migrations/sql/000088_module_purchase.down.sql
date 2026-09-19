ALTER TABLE subscription_payments
    DROP COLUMN IF EXISTS with_support,
    DROP COLUMN IF EXISTS period_months,
    DROP COLUMN IF EXISTS billing_type,
    DROP COLUMN IF EXISTS module_cart;
