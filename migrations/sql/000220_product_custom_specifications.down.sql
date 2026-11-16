ALTER TABLE inventory_transaction_lines DROP COLUMN receipt_specification_values, DROP COLUMN receipt_specification_definitions;
ALTER TABLE product_variants DROP COLUMN specification_values;
ALTER TABLE products DROP COLUMN specification_values, DROP COLUMN specification_definitions;
