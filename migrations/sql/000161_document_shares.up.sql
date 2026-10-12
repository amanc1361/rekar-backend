-- 000161_document_shares
-- لینک اشتراک سند برای مشتری (بدون ورود): توکن تصادفی ۲۵۶ بیتی، یک لینک فعال برای هر سند، قابل ابطال، شمارش بازدید.
CREATE TABLE IF NOT EXISTS document_shares (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    doc_type       VARCHAR(30) NOT NULL,
    doc_id         UUID NOT NULL,
    token          VARCHAR(64) NOT NULL UNIQUE,
    created_by     UUID,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at     TIMESTAMPTZ,
    view_count     INT NOT NULL DEFAULT 0,
    last_viewed_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS document_shares_active_uq ON document_shares (tenant_id, doc_type, doc_id) WHERE revoked_at IS NULL;
