CREATE TABLE storefront_catalog_assets (
    id UUID PRIMARY KEY,
    original_name TEXT NOT NULL,
    alt_text TEXT NOT NULL DEFAULT '',
    thumb_url TEXT NOT NULL,
    card_url TEXT NOT NULL,
    large_url TEXT NOT NULL,
    storage_keys JSONB NOT NULL,
    hashes JSONB NOT NULL,
    width INT NOT NULL CHECK (width > 0),
    height INT NOT NULL CHECK (height > 0),
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES platform_admins(id) ON DELETE SET NULL
);
