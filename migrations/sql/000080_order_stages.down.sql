DROP TABLE IF EXISTS order_stage_history;
ALTER TABLE sales_documents DROP COLUMN IF EXISTS stage_id;
ALTER TABLE customer_orders DROP COLUMN IF EXISTS stage_id;
DROP TABLE IF EXISTS order_stages;
