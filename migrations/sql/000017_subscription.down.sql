DELETE FROM permissions WHERE module_code IN ('SUBSCRIPTION', 'ADMIN');
DROP TRIGGER IF EXISTS trg_new_tenant_trial ON tenants;
DROP FUNCTION IF EXISTS create_trial_subscription();
DROP TABLE IF EXISTS zarinpal_config;
DROP TABLE IF EXISTS subscription_payments;
DROP TYPE  IF EXISTS payment_status;
DROP TABLE IF EXISTS subscriptions;
DROP TYPE  IF EXISTS subscription_status;
DROP TABLE IF EXISTS subscription_plans;
