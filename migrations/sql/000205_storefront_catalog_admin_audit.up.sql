CREATE TABLE storefront_catalog_admin_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id UUID NOT NULL REFERENCES platform_admins(id) ON DELETE RESTRICT,
    action VARCHAR(32) NOT NULL CHECK (action IN (
        'draft_saved', 'archive_imported', 'published', 'archived', 'draft_discarded', 'version_restored'
    )),
    item_kind VARCHAR(16) NOT NULL CHECK (item_kind IN ('templates', 'modules')),
    item_id UUID NOT NULL,
    package_key VARCHAR(80) NOT NULL,
    package_name VARCHAR(160) NOT NULL,
    package_version INT NOT NULL CHECK (package_version > 0),
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_storefront_catalog_admin_events_created
    ON storefront_catalog_admin_events (created_at DESC, id DESC);

CREATE INDEX idx_storefront_catalog_admin_events_item
    ON storefront_catalog_admin_events (item_kind, item_id, created_at DESC);
