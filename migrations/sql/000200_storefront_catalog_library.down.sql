DROP TABLE IF EXISTS storefront_module_catalog_versions;
DROP TABLE IF EXISTS storefront_template_catalog_versions;

DROP INDEX IF EXISTS idx_storefront_modules_catalog;
DROP INDEX IF EXISTS idx_storefront_templates_catalog;

ALTER TABLE storefront_module_packages
    DROP COLUMN IF EXISTS is_featured,
    DROP COLUMN IF EXISTS preview_image_url,
    DROP COLUMN IF EXISTS catalog_tags,
    DROP COLUMN IF EXISTS catalog_category,
    DROP COLUMN IF EXISTS catalog_status;

ALTER TABLE storefront_templates
    DROP COLUMN IF EXISTS is_featured,
    DROP COLUMN IF EXISTS preview_image_url,
    DROP COLUMN IF EXISTS catalog_tags,
    DROP COLUMN IF EXISTS catalog_category,
    DROP COLUMN IF EXISTS catalog_status;
