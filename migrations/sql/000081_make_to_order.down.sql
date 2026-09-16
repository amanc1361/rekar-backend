DROP INDEX IF EXISTS uq_production_orders_sales_line;
DROP INDEX IF EXISTS idx_production_orders_sales_doc;
ALTER TABLE production_orders DROP COLUMN IF EXISTS sales_line_id, DROP COLUMN IF EXISTS sales_document_id;
ALTER TABLE products DROP COLUMN IF EXISTS mto_quantity_source, DROP COLUMN IF EXISTS production_mode;
