ALTER TABLE storefront_module_packages
    ADD COLUMN draft_manifest JSONB,
    ADD COLUMN published_at TIMESTAMPTZ;

UPDATE storefront_module_packages
SET published_at = COALESCE(updated_at, created_at)
WHERE tenant_id IS NOT NULL;

CREATE TABLE storefront_module_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_id UUID NOT NULL REFERENCES storefront_module_packages(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    revision INT NOT NULL CHECK (revision > 0),
    manifest JSONB NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_by UUID REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (module_id, revision)
);

CREATE INDEX idx_storefront_module_versions_module
    ON storefront_module_versions (module_id, revision DESC);

INSERT INTO storefront_module_versions (module_id, tenant_id, revision, manifest, published_at)
SELECT id, tenant_id, 1, manifest, COALESCE(published_at, created_at)
FROM storefront_module_packages
WHERE tenant_id IS NOT NULL;
