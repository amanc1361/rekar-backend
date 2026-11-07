CREATE TABLE storefront_template_installations (
    tenant_id UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    template_id UUID NOT NULL REFERENCES storefront_templates(id) ON DELETE CASCADE,
    version_id UUID REFERENCES storefront_template_catalog_versions(id) ON DELETE SET NULL,
    manifest_snapshot JSONB NOT NULL,
    package_version INT NOT NULL CHECK (package_version > 0),
    installed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO storefront_template_installations (tenant_id, template_id, version_id, manifest_snapshot, package_version)
SELECT s.tenant_id, p.id, v.id, p.manifest, p.package_version
FROM storefront_settings s
JOIN storefront_templates p ON p.tenant_id IS NULL AND p.template_key=s.template_key
LEFT JOIN LATERAL (
    SELECT id FROM storefront_template_catalog_versions
    WHERE template_id=p.id ORDER BY revision DESC LIMIT 1
) v ON TRUE;

ALTER TABLE storefront_module_installations
    ADD COLUMN version_id UUID REFERENCES storefront_module_catalog_versions(id) ON DELETE SET NULL,
    ADD COLUMN manifest_snapshot JSONB,
    ADD COLUMN package_version INT;

UPDATE storefront_module_installations i
SET manifest_snapshot=p.manifest,
    package_version=p.package_version,
    version_id=v.id
FROM storefront_module_packages p
LEFT JOIN LATERAL (
    SELECT id FROM storefront_module_catalog_versions
    WHERE module_id=p.id ORDER BY revision DESC LIMIT 1
) v ON TRUE
WHERE p.id=i.package_id AND p.tenant_id IS NULL;

ALTER TABLE storefront_module_installations
    ADD CONSTRAINT storefront_module_installation_snapshot_check CHECK (
        (manifest_snapshot IS NULL AND package_version IS NULL) OR
        (manifest_snapshot IS NOT NULL AND package_version > 0)
    );
