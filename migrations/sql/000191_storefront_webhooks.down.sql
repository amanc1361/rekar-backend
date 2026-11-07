CREATE OR REPLACE FUNCTION storefront_enqueue_change(
    p_tenant_id UUID,
    p_resource_type TEXT,
    p_resource_id TEXT,
    p_event_type TEXT
) RETURNS VOID LANGUAGE plpgsql AS $$
BEGIN
    IF p_tenant_id IS NULL OR p_resource_id IS NULL OR NOT EXISTS (
        SELECT 1 FROM storefront_connector_keys k
        WHERE k.tenant_id = p_tenant_id
          AND k.revoked_at IS NULL
          AND (k.expires_at IS NULL OR k.expires_at > NOW())
          AND 'events:read' = ANY(k.scopes)
    ) THEN
        RETURN;
    END IF;

    INSERT INTO storefront_change_feed (tenant_id, resource_type, resource_id, event_type, version, occurred_at)
    VALUES (p_tenant_id, p_resource_type, p_resource_id, p_event_type, nextval('storefront_change_version_seq'), NOW())
    ON CONFLICT (tenant_id, resource_type, resource_id) DO UPDATE
       SET event_type = EXCLUDED.event_type,
           version = EXCLUDED.version,
           occurred_at = EXCLUDED.occurred_at;
END;
$$;

DROP TABLE IF EXISTS storefront_webhook_deliveries;
DROP TABLE IF EXISTS storefront_webhook_endpoints;
