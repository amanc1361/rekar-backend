-- ════════════════════════════════════════════════════════════════════
-- Migration 000043 DOWN
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS signature_data_url,
    DROP COLUMN IF EXISTS signed_at;
