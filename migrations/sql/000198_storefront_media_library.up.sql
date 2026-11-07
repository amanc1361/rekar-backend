CREATE TABLE storefront_media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    original_name VARCHAR(255) NOT NULL,
    alt_text VARCHAR(300) NOT NULL DEFAULT '',
    thumb_url TEXT NOT NULL,
    card_url TEXT NOT NULL,
    large_url TEXT NOT NULL,
    storage_keys JSONB NOT NULL DEFAULT '[]'::jsonb,
    width INT NOT NULL CHECK (width > 0),
    height INT NOT NULL CHECK (height > 0),
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_storefront_media_tenant_created
    ON storefront_media (tenant_id, created_at DESC);
