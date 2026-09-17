ALTER TABLE sales_document_lines DROP COLUMN IF EXISTS options_summary, DROP COLUMN IF EXISTS options_snapshot;
DROP TABLE IF EXISTS product_option_values;
DROP TABLE IF EXISTS product_options;
ALTER TABLE products DROP COLUMN IF EXISTS pricing_unit_label, DROP COLUMN IF EXISTS base_price, DROP COLUMN IF EXISTS pricing_mode;
