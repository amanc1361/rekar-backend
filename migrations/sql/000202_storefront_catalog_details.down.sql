ALTER TABLE storefront_module_catalog_versions DROP COLUMN IF EXISTS release_notes;
ALTER TABLE storefront_template_catalog_versions DROP COLUMN IF EXISTS release_notes;

ALTER TABLE storefront_module_packages
    DROP COLUMN IF EXISTS draft_catalog_metadata,
    DROP COLUMN IF EXISTS release_notes,
    DROP COLUMN IF EXISTS gallery_image_urls;

ALTER TABLE storefront_templates
    DROP COLUMN IF EXISTS draft_catalog_metadata,
    DROP COLUMN IF EXISTS release_notes,
    DROP COLUMN IF EXISTS gallery_image_urls;
