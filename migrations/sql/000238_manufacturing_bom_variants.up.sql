ALTER TABLE bills_of_materials ADD COLUMN output_variant_id uuid REFERENCES product_variants(id);
ALTER TABLE bom_items ADD COLUMN component_variant_id uuid REFERENCES product_variants(id);
