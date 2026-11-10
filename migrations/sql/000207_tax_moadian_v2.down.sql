DROP TABLE IF EXISTS tax_moadian_payments;
DROP INDEX IF EXISTS idx_tax_submissions_reconcile;
ALTER TABLE tax_submissions
    DROP COLUMN IF EXISTS workbench_data,
    DROP COLUMN IF EXISTS official_received_at,
    DROP COLUMN IF EXISTS official_warnings,
    DROP COLUMN IF EXISTS official_errors,
    DROP COLUMN IF EXISTS official_uid,
    DROP COLUMN IF EXISTS invoice_schema_version,
    DROP COLUMN IF EXISTS invoice_adapter,
    DROP COLUMN IF EXISTS invoice_subject,
    DROP COLUMN IF EXISTS invoice_pattern,
    DROP COLUMN IF EXISTS invoice_type;
