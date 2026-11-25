ALTER TABLE purchase_invoice_lines
    ADD COLUMN receipt_specification_values JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN receipt_specification_definitions JSONB NOT NULL DEFAULT '[]'::jsonb;
