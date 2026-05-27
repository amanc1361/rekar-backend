DELETE FROM permissions WHERE module_code = 'MOADIAN';
DROP INDEX IF EXISTS idx_sales_documents_moadian_status;
ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS moadian_irtaxid,
    DROP COLUMN IF EXISTS moadian_reference,
    DROP COLUMN IF EXISTS moadian_status,
    DROP COLUMN IF EXISTS moadian_submitted_at;
DROP TABLE IF EXISTS moadian_submissions;
DROP TYPE IF EXISTS moadian_submission_status;
DROP TABLE IF EXISTS moadian_config;
