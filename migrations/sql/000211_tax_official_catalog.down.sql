ALTER TABLE tax_item_codes
    DROP COLUMN IF EXISTS official_description,
    DROP COLUMN IF EXISTS official_vat_rate,
    DROP COLUMN IF EXISTS official_run_date,
    DROP COLUMN IF EXISTS verified_at,
    DROP COLUMN IF EXISTS verification_source;
DROP TABLE IF EXISTS tax_official_units;
DROP TABLE IF EXISTS tax_official_items;
DROP TABLE IF EXISTS tax_official_catalog_rejections;
DROP TABLE IF EXISTS tax_official_catalog_imports;
