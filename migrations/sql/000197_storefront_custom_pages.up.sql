CREATE TABLE storefront_pages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    slug VARCHAR(64) NOT NULL,
    title VARCHAR(160) NOT NULL,
    is_published BOOLEAN NOT NULL DEFAULT FALSE,
    published_manifest JSONB NOT NULL,
    draft_manifest JSONB,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (tenant_id, slug),
    CHECK (btrim(slug) <> ''),
    CHECK (btrim(title) <> '')
);

CREATE INDEX idx_storefront_pages_public
    ON storefront_pages (tenant_id, slug) WHERE is_published;

CREATE TABLE storefront_page_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    page_id UUID NOT NULL REFERENCES storefront_pages(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    revision INT NOT NULL CHECK (revision > 0),
    manifest JSONB NOT NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_by UUID REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (page_id, revision)
);

CREATE INDEX idx_storefront_page_versions_page
    ON storefront_page_versions (page_id, revision DESC);
