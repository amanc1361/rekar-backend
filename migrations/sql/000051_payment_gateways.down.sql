ALTER TABLE customer_orders DROP COLUMN IF EXISTS payment_transaction_id;

DROP TABLE IF EXISTS payment_transactions;
DROP TYPE IF EXISTS payment_transaction_status;
DROP TABLE IF EXISTS payment_gateways;

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions
  WHERE code IN (
    'store:payment_gateway:read', 'store:payment_gateway:manage'
  )
);
DELETE FROM permissions WHERE code IN (
  'store:payment_gateway:read', 'store:payment_gateway:manage'
);
