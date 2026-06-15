ALTER TABLE customer_orders
    DROP COLUMN IF EXISTS shipping_method_id,
    DROP COLUMN IF EXISTS shipping_method_name;

DROP TABLE IF EXISTS shipping_methods;
