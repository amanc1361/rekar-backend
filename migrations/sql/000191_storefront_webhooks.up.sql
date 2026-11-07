CREATE TABLE storefront_webhook_endpoints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    url TEXT NOT NULL CHECK (btrim(url) <> ''),
    events TEXT[] NOT NULL CHECK (cardinality(events) > 0),
    secret_ciphertext BYTEA NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_success_at TIMESTAMPTZ,
    last_failure_at TIMESTAMPTZ,
    consecutive_failures INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_storefront_webhook_endpoints_tenant
    ON storefront_webhook_endpoints (tenant_id, created_at DESC);

CREATE TABLE storefront_webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    endpoint_id UUID NOT NULL REFERENCES storefront_webhook_endpoints(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    change_version BIGINT NOT NULL,
    event_type VARCHAR(60) NOT NULL,
    resource_type VARCHAR(30) NOT NULL,
    resource_id VARCHAR(100) NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'delivering', 'succeeded', 'dead')),
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    response_code INT,
    last_error VARCHAR(500) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (endpoint_id, change_version)
);

CREATE INDEX idx_storefront_webhook_deliveries_due
    ON storefront_webhook_deliveries (next_attempt_at, created_at)
    WHERE status = 'pending';

CREATE INDEX idx_storefront_webhook_deliveries_endpoint
    ON storefront_webhook_deliveries (endpoint_id, created_at DESC);

CREATE OR REPLACE FUNCTION storefront_enqueue_change(
    p_tenant_id UUID,
    p_resource_type TEXT,
    p_resource_id TEXT,
    p_event_type TEXT
) RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    next_version BIGINT;
    event_time TIMESTAMPTZ := NOW();
BEGIN
    IF p_tenant_id IS NULL OR p_resource_id IS NULL OR (NOT EXISTS (
        SELECT 1 FROM storefront_connector_keys k
        WHERE k.tenant_id = p_tenant_id
          AND k.revoked_at IS NULL
          AND (k.expires_at IS NULL OR k.expires_at > NOW())
          AND 'events:read' = ANY(k.scopes)
    ) AND NOT EXISTS (
        SELECT 1 FROM storefront_webhook_endpoints e
        WHERE e.tenant_id = p_tenant_id AND e.is_active
    )) THEN
        RETURN;
    END IF;

    next_version := nextval('storefront_change_version_seq');
    INSERT INTO storefront_change_feed (tenant_id, resource_type, resource_id, event_type, version, occurred_at)
    VALUES (p_tenant_id, p_resource_type, p_resource_id, p_event_type, next_version, event_time)
    ON CONFLICT (tenant_id, resource_type, resource_id) DO UPDATE
       SET event_type = EXCLUDED.event_type,
           version = EXCLUDED.version,
           occurred_at = EXCLUDED.occurred_at;

    INSERT INTO storefront_webhook_deliveries
        (endpoint_id, tenant_id, change_version, event_type, resource_type, resource_id, occurred_at)
    SELECT e.id, p_tenant_id, next_version, p_event_type, p_resource_type, p_resource_id, event_time
      FROM storefront_webhook_endpoints e
     WHERE e.tenant_id = p_tenant_id
       AND e.is_active
       AND (p_event_type = ANY(e.events) OR '*' = ANY(e.events))
    ON CONFLICT (endpoint_id, change_version) DO NOTHING;
END;
$$;

