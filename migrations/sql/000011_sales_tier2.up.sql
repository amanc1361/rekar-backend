-- ════════════════════════════════════════════════════════════════════
-- Migration 000011: Sales — tier-2 features
-- ════════════════════════════════════════════════════════════════════

-- ── Sales: تخفیف کلی فاکتور ────────────────────────────────────────
-- discount_amount = sum(line_discount) + overall_discount

ALTER TABLE sales_documents
  ADD COLUMN IF NOT EXISTS overall_discount NUMERIC(20,2) NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS overall_discount_pct NUMERIC(5,2) NOT NULL DEFAULT 0;

-- ── Bulk payment allocation: link یک پرداخت به چندین فاکتور ──────
-- در حال حاضر sales_payments.sales_document_id فقط یک invoice ـه.
-- این جدول جدید permits multi-invoice allocation.

CREATE TABLE IF NOT EXISTS sales_payment_allocations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id        UUID NOT NULL REFERENCES sales_payments(id) ON DELETE CASCADE,
    sales_document_id UUID NOT NULL REFERENCES sales_documents(id),
    amount            NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_payment_allocs_payment ON sales_payment_allocations(payment_id);
CREATE INDEX idx_payment_allocs_doc ON sales_payment_allocations(sales_document_id);
