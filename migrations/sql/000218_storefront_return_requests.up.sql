CREATE TABLE storefront_return_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    order_id UUID NOT NULL REFERENCES shop_orders(id) ON DELETE CASCADE,
    customer_session_id UUID REFERENCES storefront_customer_sessions(id) ON DELETE SET NULL,
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 10 AND 1000),
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
    admin_note TEXT NOT NULL DEFAULT '',
    reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX storefront_return_requests_pending_uq ON storefront_return_requests(order_id) WHERE status='pending';
CREATE INDEX storefront_return_requests_tenant_status_idx ON storefront_return_requests(tenant_id,status,created_at DESC);
