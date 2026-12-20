DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM bills_of_materials WHERE output_variant_id IS NOT NULL)OR EXISTS(SELECT 1 FROM bom_items WHERE component_variant_id IS NOT NULL) THEN
  RAISE EXCEPTION 'BOM variant references exist; retain schema';
 END IF;
END $$;
ALTER TABLE bom_items DROP COLUMN component_variant_id;
ALTER TABLE bills_of_materials DROP COLUMN output_variant_id;
