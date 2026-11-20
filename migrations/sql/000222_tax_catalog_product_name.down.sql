DROP INDEX tax_official_items_name_word_idx;
DROP INDEX tax_official_items_volumes_idx;
ALTER TABLE tax_official_items DROP COLUMN volumes_ml;
DROP FUNCTION tax_catalog_volume_ml(text);
