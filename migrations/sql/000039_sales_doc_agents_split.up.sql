-- ════════════════════════════════════════════════════════════════════
-- Migration 000039: Sales Phase 3.1 — Split Commission Persistence
--
-- ذخیره‌ی shares متعدد برای هر فاکتور (قبل از Confirm).
-- بدون این جدول، shares فقط در RAM وجود دارد و قابل ویرایش/بازبینی نیست.
-- ════════════════════════════════════════════════════════════════════

CREATE TABLE IF NOT EXISTS sales_document_agents (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    sales_document_id UUID NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    agent_id          UUID NOT NULL REFERENCES sales_agents(id) ON DELETE RESTRICT,

    share_percent     DECIMAL(10, 4) NOT NULL DEFAULT 100
        CHECK (share_percent > 0 AND share_percent <= 100),
    is_primary        BOOLEAN NOT NULL DEFAULT FALSE,

    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- یک agent فقط یک بار در یک فاکتور
    UNIQUE(sales_document_id, agent_id)
);

CREATE INDEX IF NOT EXISTS idx_sales_doc_agents_doc
    ON sales_document_agents(sales_document_id);
CREATE INDEX IF NOT EXISTS idx_sales_doc_agents_agent
    ON sales_document_agents(tenant_id, agent_id);

COMMENT ON TABLE sales_document_agents IS
    'Split commission: ذخیره agents مرتبط با هر فاکتور قبل از Confirm — تا قابل ویرایش و audit باشد';
COMMENT ON COLUMN sales_document_agents.is_primary IS
    'فقط یکی از agents در یک فاکتور می‌تواند primary باشد (همان sales_documents.sales_agent_id)';
