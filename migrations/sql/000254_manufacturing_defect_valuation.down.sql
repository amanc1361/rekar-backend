DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM production_receipts WHERE defect_recovery_value IS NOT NULL OR defect_loss <> 0) THEN
    RAISE EXCEPTION 'Defect valuation data exists; retain schema';
  END IF;
END $$;
DELETE FROM posting_template_lines WHERE amount_field_id=(SELECT id FROM posting_field_definitions WHERE key='MFG_DEFECT_LOSS');
DELETE FROM posting_contract_fields WHERE field_id=(SELECT id FROM posting_field_definitions WHERE key='MFG_DEFECT_LOSS');
DELETE FROM posting_field_definitions WHERE key='MFG_DEFECT_LOSS';
ALTER TABLE production_receipts DROP COLUMN defect_recovery_value, DROP COLUMN defect_loss;
