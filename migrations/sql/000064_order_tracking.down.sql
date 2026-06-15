ALTER TABLE customer_orders
    DROP COLUMN IF EXISTS tracking_code,
    DROP COLUMN IF EXISTS tracking_carrier;
