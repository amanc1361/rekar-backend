CREATE SEQUENCE storefront_change_version_seq AS BIGINT;

CREATE TABLE storefront_change_feed (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    resource_type VARCHAR(30) NOT NULL,
    resource_id VARCHAR(100) NOT NULL,
    event_type VARCHAR(60) NOT NULL,
    version BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, resource_type, resource_id)
);

CREATE INDEX idx_storefront_change_feed_cursor
    ON storefront_change_feed (tenant_id, version);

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

CREATE OR REPLACE FUNCTION storefront_product_change_trigger() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    row_tenant UUID := COALESCE(NEW.tenant_id, OLD.tenant_id);
    row_id UUID := COALESCE(NEW.id, OLD.id);
BEGIN
    PERFORM storefront_enqueue_change(row_tenant, 'product', row_id::TEXT,
        CASE WHEN TG_OP = 'DELETE' THEN 'product.deleted' ELSE 'product.updated' END);
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE OR REPLACE FUNCTION storefront_product_child_change_trigger() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    row_tenant UUID := COALESCE(NEW.tenant_id, OLD.tenant_id);
    product UUID := COALESCE(NEW.product_id, OLD.product_id);
BEGIN
    PERFORM storefront_enqueue_change(row_tenant, 'product', product::TEXT, 'product.updated');
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE OR REPLACE FUNCTION storefront_variant_child_change_trigger() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    row_tenant UUID := COALESCE(NEW.tenant_id, OLD.tenant_id);
    variant UUID := COALESCE(NEW.variant_id, OLD.variant_id);
    product UUID;
BEGIN
    SELECT product_id INTO product FROM product_variants WHERE id = variant;
    IF product IS NOT NULL THEN
        PERFORM storefront_enqueue_change(row_tenant, 'product', product::TEXT, 'product.updated');
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE OR REPLACE FUNCTION storefront_singleton_change_trigger() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    row_tenant UUID := COALESCE(NEW.tenant_id, OLD.tenant_id);
BEGIN
    PERFORM storefront_enqueue_change(row_tenant, TG_ARGV[0], TG_ARGV[0], TG_ARGV[0] || '.updated');
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE OR REPLACE FUNCTION storefront_order_change_trigger() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    row_tenant UUID := COALESCE(NEW.tenant_id, OLD.tenant_id);
    row_id UUID := COALESCE(NEW.id, OLD.id);
BEGIN
    PERFORM storefront_enqueue_change(row_tenant, 'order', row_id::TEXT,
        CASE WHEN TG_OP = 'INSERT' THEN 'order.created' ELSE 'order.updated' END);
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE TRIGGER trg_storefront_change_products
AFTER INSERT OR UPDATE OR DELETE ON products
FOR EACH ROW EXECUTE FUNCTION storefront_product_change_trigger();

CREATE TRIGGER trg_storefront_change_variants
AFTER INSERT OR UPDATE OR DELETE ON product_variants
FOR EACH ROW EXECUTE FUNCTION storefront_product_child_change_trigger();

CREATE TRIGGER trg_storefront_change_listings
AFTER INSERT OR UPDATE OR DELETE ON product_storefront
FOR EACH ROW EXECUTE FUNCTION storefront_product_child_change_trigger();

CREATE TRIGGER trg_storefront_change_images
AFTER INSERT OR UPDATE OR DELETE ON product_images
FOR EACH ROW EXECUTE FUNCTION storefront_product_child_change_trigger();

CREATE TRIGGER trg_storefront_change_prices
AFTER INSERT OR UPDATE OR DELETE ON product_variant_prices
FOR EACH ROW EXECUTE FUNCTION storefront_variant_child_change_trigger();

CREATE TRIGGER trg_storefront_change_stock
AFTER INSERT OR UPDATE OR DELETE ON stock_items
FOR EACH ROW EXECUTE FUNCTION storefront_variant_child_change_trigger();

CREATE TRIGGER trg_storefront_change_settings
AFTER INSERT OR UPDATE OR DELETE ON storefront_settings
FOR EACH ROW EXECUTE FUNCTION storefront_singleton_change_trigger('store');

CREATE TRIGGER trg_storefront_change_shipping
AFTER INSERT OR UPDATE OR DELETE ON shipping_methods
FOR EACH ROW EXECUTE FUNCTION storefront_singleton_change_trigger('shipping');

CREATE TRIGGER trg_storefront_change_orders
AFTER INSERT OR UPDATE ON shop_orders
FOR EACH ROW EXECUTE FUNCTION storefront_order_change_trigger();

