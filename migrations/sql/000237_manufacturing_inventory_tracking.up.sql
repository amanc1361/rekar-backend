ALTER TABLE material_issue_items ADD COLUMN batch_id uuid REFERENCES inventory_batches(id),ADD COLUMN serials text[] NOT NULL DEFAULT '{}';
ALTER TABLE production_receipts ADD COLUMN variant_id uuid REFERENCES product_variants(id),ADD COLUMN batch_number text NOT NULL DEFAULT '',
 ADD COLUMN serials text[] NOT NULL DEFAULT '{}',ADD COLUMN production_date date,ADD COLUMN expiration_date date;
ALTER TABLE material_return_items ADD COLUMN serials text[] NOT NULL DEFAULT '{}';
