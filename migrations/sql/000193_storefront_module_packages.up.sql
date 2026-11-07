CREATE TABLE storefront_module_packages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    module_key VARCHAR(80) NOT NULL,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    package_version INT NOT NULL CHECK (package_version > 0),
    source VARCHAR(20) NOT NULL CHECK (source IN ('builtin', 'imported', 'custom')),
    manifest JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    CHECK (btrim(module_key) <> ''),
    CHECK (btrim(name) <> '')
);

CREATE UNIQUE INDEX uq_storefront_module_packages_global_key
    ON storefront_module_packages (module_key) WHERE tenant_id IS NULL;
CREATE UNIQUE INDEX uq_storefront_module_packages_tenant_key
    ON storefront_module_packages (tenant_id, module_key) WHERE tenant_id IS NOT NULL;

CREATE TABLE storefront_module_installations (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    package_id UUID NOT NULL REFERENCES storefront_module_packages(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0 CHECK (sort_order BETWEEN 0 AND 100),
    installed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, package_id)
);

CREATE INDEX idx_storefront_module_installations_public
    ON storefront_module_installations (tenant_id, enabled, sort_order);

