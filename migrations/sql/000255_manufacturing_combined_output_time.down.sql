DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM production_receipts WHERE defective_quantity <> 0 OR actual_minutes IS NOT NULL)
     OR EXISTS (SELECT 1 FROM bills_of_materials WHERE minutes_per_unit <> 0)
     OR EXISTS (SELECT 1 FROM warehouses WHERE sale_blocked) THEN
    RAISE EXCEPTION 'Combined output, time or warehouse sale policy data exists; retain schema';
  END IF;
END $$;
ALTER TABLE production_receipts DROP CONSTRAINT production_receipt_defect_details;
ALTER TABLE production_receipts ADD CONSTRAINT production_receipt_defect_details CHECK((output_kind='healthy'AND defect_type=''AND defect_reason='')OR(output_kind='defective'AND defect_type<>''AND length(trim(defect_reason))>0 AND warehouse_id IS NOT NULL));
ALTER TABLE production_receipts DROP CONSTRAINT production_receipt_combined_output,
  DROP COLUMN defective_quantity, DROP COLUMN defective_warehouse_id,
  DROP COLUMN defective_inventory_transaction_id, DROP COLUMN defective_inventory_value,
  DROP COLUMN defective_batch_number, DROP COLUMN defective_serials, DROP COLUMN defective_production_date, DROP COLUMN defective_expiration_date,
  DROP COLUMN actual_minutes;
ALTER TABLE bills_of_materials DROP COLUMN minutes_per_unit;
ALTER TABLE warehouses DROP COLUMN sale_blocked;
