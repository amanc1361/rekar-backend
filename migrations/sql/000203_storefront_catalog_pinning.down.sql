ALTER TABLE storefront_module_installations
    DROP CONSTRAINT IF EXISTS storefront_module_installation_snapshot_check,
    DROP COLUMN IF EXISTS package_version,
    DROP COLUMN IF EXISTS manifest_snapshot,
    DROP COLUMN IF EXISTS version_id;

DROP TABLE IF EXISTS storefront_template_installations;
