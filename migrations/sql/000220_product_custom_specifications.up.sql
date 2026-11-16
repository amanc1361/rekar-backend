ALTER TABLE products
    ADD COLUMN specification_definitions JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN specification_values JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE product_variants
    ADD COLUMN specification_values JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE inventory_transaction_lines
    ADD COLUMN receipt_specification_values JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN receipt_specification_definitions JSONB NOT NULL DEFAULT '[]'::jsonb;

