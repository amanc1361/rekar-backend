DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM material_issue_items WHERE batch_id IS NOT NULL OR cardinality(serials)>0)
 OR EXISTS(SELECT 1 FROM production_receipts WHERE variant_id IS NOT NULL OR batch_number<>'' OR cardinality(serials)>0 OR production_date IS NOT NULL OR expiration_date IS NOT NULL)
 OR EXISTS(SELECT 1 FROM material_return_items WHERE cardinality(serials)>0) THEN
  RAISE EXCEPTION 'Manufacturing tracking exists; preserve additive schema';
 END IF;
END $$;
ALTER TABLE material_issue_items DROP COLUMN batch_id,DROP COLUMN serials;
ALTER TABLE production_receipts DROP COLUMN variant_id,DROP COLUMN batch_number,DROP COLUMN serials,DROP COLUMN production_date,DROP COLUMN expiration_date;
ALTER TABLE material_return_items DROP COLUMN serials;
