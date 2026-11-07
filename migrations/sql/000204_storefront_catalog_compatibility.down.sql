ALTER TABLE storefront_module_catalog_versions DROP COLUMN IF EXISTS catalog_metadata;
ALTER TABLE storefront_template_catalog_versions DROP COLUMN IF EXISTS catalog_metadata;

ALTER TABLE storefront_module_packages
    DROP COLUMN IF EXISTS required_module_keys,
    DROP COLUMN IF EXISTS max_engine_version,
    DROP COLUMN IF EXISTS min_engine_version;

ALTER TABLE storefront_templates
    DROP COLUMN IF EXISTS required_module_keys,
    DROP COLUMN IF EXISTS max_engine_version,
    DROP COLUMN IF EXISTS min_engine_version;
