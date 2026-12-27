ALTER TABLE warehouses ADD COLUMN sale_blocked boolean NOT NULL DEFAULT false;
-- Legacy defective receipts had no stock status. Conservatively quarantine
-- their destination warehouses so existing defective stock cannot be sold.
UPDATE warehouses w SET sale_blocked=true
WHERE EXISTS (SELECT 1 FROM production_receipts r WHERE r.tenant_id=w.tenant_id
  AND r.warehouse_id=w.id AND r.status='posted' AND r.output_kind='defective');

ALTER TABLE bills_of_materials ADD COLUMN minutes_per_unit numeric(18,4) NOT NULL DEFAULT 0 CHECK (minutes_per_unit >= 0);

ALTER TABLE production_receipts
  ADD COLUMN defective_quantity numeric(20,4) NOT NULL DEFAULT 0 CHECK (defective_quantity >= 0),
  ADD COLUMN defective_warehouse_id uuid REFERENCES warehouses(id),
  ADD COLUMN defective_inventory_transaction_id uuid REFERENCES inventory_transactions(id),
  ADD COLUMN defective_inventory_value numeric(20,4) NOT NULL DEFAULT 0 CHECK (defective_inventory_value >= 0),
  ADD COLUMN defective_batch_number text NOT NULL DEFAULT '',
  ADD COLUMN defective_serials text[] NOT NULL DEFAULT '{}',
  ADD COLUMN defective_production_date date,
  ADD COLUMN defective_expiration_date date,
  ADD COLUMN actual_minutes numeric(18,4) CHECK (actual_minutes >= 0),
  ADD CONSTRAINT production_receipt_combined_output CHECK (
    defective_quantity = 0 OR (output_kind = 'healthy' AND defective_warehouse_id IS NOT NULL AND quantity > 0));

ALTER TABLE production_receipts DROP CONSTRAINT production_receipt_defect_details;
ALTER TABLE production_receipts ADD CONSTRAINT production_receipt_defect_details CHECK (
  (output_kind='healthy' AND defective_quantity=0 AND defect_type='' AND defect_reason='')
  OR (output_kind='defective' AND defective_quantity=0 AND defect_type<>'' AND length(trim(defect_reason))>0 AND warehouse_id IS NOT NULL)
  OR (output_kind='healthy' AND defective_quantity>0 AND defect_type<>'' AND length(trim(defect_reason))>0 AND defective_warehouse_id IS NOT NULL));

-- The existing receipt's quantity remains the healthy quantity. Historical
-- defective-only receipts keep output_kind='defective' and their old meaning.
