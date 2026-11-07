ALTER TABLE storefront_templates
    ADD COLUMN gallery_image_urls TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN release_notes TEXT NOT NULL DEFAULT '',
    ADD COLUMN draft_catalog_metadata JSONB;

ALTER TABLE storefront_module_packages
    ADD COLUMN gallery_image_urls TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN release_notes TEXT NOT NULL DEFAULT '',
    ADD COLUMN draft_catalog_metadata JSONB;

ALTER TABLE storefront_template_catalog_versions
    ADD COLUMN release_notes TEXT NOT NULL DEFAULT '';

ALTER TABLE storefront_module_catalog_versions
    ADD COLUMN release_notes TEXT NOT NULL DEFAULT '';
