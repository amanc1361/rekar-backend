ALTER TABLE storefront_templates
    ADD COLUMN catalog_status VARCHAR(20) NOT NULL DEFAULT 'published'
        CHECK (catalog_status IN ('draft', 'published', 'archived')),
    ADD COLUMN catalog_category VARCHAR(50) NOT NULL DEFAULT 'general',
    ADD COLUMN catalog_tags TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN preview_image_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN is_featured BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE storefront_module_packages
    ADD COLUMN catalog_status VARCHAR(20) NOT NULL DEFAULT 'published'
        CHECK (catalog_status IN ('draft', 'published', 'archived')),
    ADD COLUMN catalog_category VARCHAR(50) NOT NULL DEFAULT 'general',
    ADD COLUMN catalog_tags TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN preview_image_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN is_featured BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX idx_storefront_templates_catalog
    ON storefront_templates (catalog_status, is_featured DESC, name)
    WHERE tenant_id IS NULL;

CREATE INDEX idx_storefront_modules_catalog
    ON storefront_module_packages (catalog_status, is_featured DESC, name)
    WHERE tenant_id IS NULL;

CREATE TABLE storefront_template_catalog_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL REFERENCES storefront_templates(id) ON DELETE CASCADE,
    revision INT NOT NULL CHECK (revision > 0),
    manifest JSONB NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_by UUID REFERENCES platform_admins(id) ON DELETE SET NULL,
    UNIQUE (template_id, revision)
);

CREATE TABLE storefront_module_catalog_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_id UUID NOT NULL REFERENCES storefront_module_packages(id) ON DELETE CASCADE,
    revision INT NOT NULL CHECK (revision > 0),
    manifest JSONB NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_by UUID REFERENCES platform_admins(id) ON DELETE SET NULL,
    UNIQUE (module_id, revision)
);

INSERT INTO storefront_template_catalog_versions (template_id, revision, manifest, published_at)
SELECT id, 1, manifest, COALESCE(published_at, created_at)
FROM storefront_templates
WHERE tenant_id IS NULL;

INSERT INTO storefront_module_catalog_versions (module_id, revision, manifest, published_at)
SELECT id, 1, manifest, COALESCE(published_at, created_at)
FROM storefront_module_packages
WHERE tenant_id IS NULL;
