DELETE FROM tenant_module_overrides WHERE module_code = 'RETAIL';
DELETE FROM tenant_subscriptions WHERE module_code = 'RETAIL';
DELETE FROM plan_modules WHERE module_code = 'RETAIL';
DELETE FROM module_dependencies WHERE module_code = 'RETAIL' OR requires = 'RETAIL';
DELETE FROM module_prices WHERE module_code = 'RETAIL';
DELETE FROM modules WHERE code = 'RETAIL';

-- SHOP and STOREFRONT deliberately remain active: rolling back the new product
-- must never revoke access to the pre-existing products.
