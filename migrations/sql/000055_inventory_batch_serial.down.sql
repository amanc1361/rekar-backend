ALTER TABLE stock_movements DROP COLUMN IF EXISTS batch_id;
DROP TABLE IF EXISTS inventory_serials;
DROP TABLE IF EXISTS inventory_batches;
ALTER TABLE products DROP COLUMN IF EXISTS tracking_mode;
DROP TYPE IF EXISTS serial_status;
DROP TYPE IF EXISTS product_tracking_mode;
