DROP TABLE IF EXISTS customer_order_lines;
DROP TABLE IF EXISTS customer_orders;
DROP TYPE IF EXISTS customer_order_payment_method;
DROP TYPE IF EXISTS customer_order_status;
DROP TABLE IF EXISTS product_storefront;
DROP TABLE IF EXISTS storefront_settings;

ALTER TABLE tenants DROP CONSTRAINT IF EXISTS chk_tenants_subdomain_format;
ALTER TABLE tenants DROP COLUMN IF EXISTS subdomain;

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions
  WHERE code IN (
    'store:storefront:read', 'store:storefront:manage',
    'store:order:read', 'store:order:manage'
  )
);
DELETE FROM permissions WHERE code IN (
  'store:storefront:read', 'store:storefront:manage',
  'store:order:read', 'store:order:manage'
);
