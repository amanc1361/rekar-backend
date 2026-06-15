DROP TABLE IF EXISTS store_credit_movements;
DROP TABLE IF EXISTS store_credits;
DROP TABLE IF EXISTS pos_payments;
DROP TABLE IF EXISTS pos_sales;
DROP TYPE IF EXISTS pos_sale_status;
DROP TYPE IF EXISTS pos_payment_method;

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions WHERE code LIKE 'store:%'
);
DELETE FROM permissions WHERE code LIKE 'store:%';
DELETE FROM modules WHERE code = 'STOREFRONT';
