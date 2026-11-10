-- API v2 observability, workbench metadata and credit/mixed invoice payments.
ALTER TABLE tax_submissions
    ADD COLUMN invoice_type SMALLINT NOT NULL DEFAULT 1 CHECK (invoice_type BETWEEN 1 AND 3),
    ADD COLUMN invoice_pattern SMALLINT NOT NULL DEFAULT 1 CHECK (invoice_pattern IN (1,2,3,4,5,6,7,8,9,11,13,14)),
    ADD COLUMN invoice_subject SMALLINT NOT NULL DEFAULT 1 CHECK (invoice_subject BETWEEN 1 AND 4),
    ADD COLUMN invoice_adapter VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN invoice_schema_version INTEGER NOT NULL DEFAULT 1 CHECK (invoice_schema_version > 0),
    ADD COLUMN official_uid UUID,
    ADD COLUMN official_errors JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN official_warnings JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN official_received_at TIMESTAMPTZ,
    ADD COLUMN workbench_data JSONB NOT NULL DEFAULT '{}'::jsonb;

-- نسخه های قدیمی snapshot برگشت فروش نوع تسویه را ثبت نمی کردند.
UPDATE tax_submissions ts
SET document = jsonb_set(ts.document, '{settlement_type}', to_jsonb(si.settlement_type), true)
FROM sale_returns sr JOIN sale_invoices si ON si.id = sr.original_invoice_id
WHERE ts.source_type='SALE_RETURN' AND ts.source_id=sr.id
  AND COALESCE(ts.document->>'settlement_type','')='';

-- طبقه بندی نسخه های قبلی صف بر اساس Adapter واقعی فروشگاه؛ payload دوباره ساخته نمی شود.
UPDATE tax_submissions
SET invoice_type = CASE WHEN COALESCE(document#>>'{party,national_id}','')='' AND COALESCE(document#>>'{party,economic_code}','')='' THEN 2 ELSE 1 END,
    invoice_pattern = 1,
    invoice_subject = CASE WHEN source_type='SALE_RETURN' THEN 4 ELSE 1 END
WHERE source_type IN ('SALE_INVOICE','SALE_RETURN');

UPDATE tax_submissions
SET invoice_adapter = 'store.sale.v79', invoice_schema_version = 1
WHERE source_type IN ('SALE_INVOICE','SALE_RETURN') AND official_reference IS NULL;

CREATE INDEX idx_tax_submissions_reconcile
    ON tax_submissions (status, last_inquiry_at, submitted_at)
    WHERE status = 'submitted';

CREATE TABLE tax_moadian_payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    submission_id       UUID NOT NULL REFERENCES tax_submissions(id) ON DELETE CASCADE,
    amount              NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    payment_date        TIMESTAMPTZ NOT NULL,
    payment_method      VARCHAR(20) NOT NULL CHECK (payment_method IN ('CHEQUE','BARTER','CASH','POS','INTERNET','CARD','TRANSFER','OTHER')),
    terminal_number     VARCHAR(100),
    reference_number    VARCHAR(200),
    request_status      VARCHAR(20) NOT NULL DEFAULT 'pending',
    response_code       VARCHAR(100),
    response_message    TEXT,
    created_by          UUID NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    submitted_at        TIMESTAMPTZ
);
CREATE INDEX idx_tax_moadian_payments_submission ON tax_moadian_payments (submission_id, created_at DESC);
CREATE UNIQUE INDEX tax_moadian_payment_idempotency
    ON tax_moadian_payments (tenant_id, submission_id, payment_date, amount, payment_method, COALESCE(reference_number, ''))
    WHERE request_status <> 'failed';
