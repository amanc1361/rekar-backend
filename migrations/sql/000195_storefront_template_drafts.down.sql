DROP TABLE IF EXISTS storefront_template_versions;

ALTER TABLE storefront_templates
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS draft_manifest;
