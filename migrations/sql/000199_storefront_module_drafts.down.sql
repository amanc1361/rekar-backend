DROP TABLE IF EXISTS storefront_module_versions;

ALTER TABLE storefront_module_packages
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS draft_manifest;
