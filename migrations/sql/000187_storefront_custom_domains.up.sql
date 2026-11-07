CREATE TABLE storefront_domains (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    hostname VARCHAR(253) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    verification_token VARCHAR(64) NOT NULL,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT storefront_domains_hostname_lower CHECK (hostname = LOWER(hostname)),
    CONSTRAINT storefront_domains_status_check CHECK (status IN ('pending', 'verified')),
    CONSTRAINT storefront_domains_hostname_unique UNIQUE (hostname)
);

CREATE INDEX idx_storefront_domains_tenant ON storefront_domains (tenant_id, created_at);
CREATE INDEX idx_storefront_domains_verified ON storefront_domains (hostname) WHERE status = 'verified';
