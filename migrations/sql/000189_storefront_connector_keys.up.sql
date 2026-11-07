CREATE TABLE storefront_connector_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    key_prefix VARCHAR(24) NOT NULL,
    key_hash CHAR(64) NOT NULL UNIQUE,
    scopes TEXT[] NOT NULL,
    allowed_origins TEXT[] NOT NULL DEFAULT '{}',
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT storefront_connector_keys_name_nonempty CHECK (btrim(name) <> ''),
    CONSTRAINT storefront_connector_keys_scopes_nonempty CHECK (cardinality(scopes) > 0)
);

CREATE INDEX idx_storefront_connector_keys_tenant
    ON storefront_connector_keys (tenant_id, created_at DESC);

