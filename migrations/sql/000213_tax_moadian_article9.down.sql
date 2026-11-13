DROP INDEX IF EXISTS idx_tax_submissions_send_rule;
ALTER TABLE tax_submissions
    DROP COLUMN IF EXISTS article9_confirmed_at,
    DROP COLUMN IF EXISTS article9_confirmed_by,
    DROP COLUMN IF EXISTS registered_at,
    DROP COLUMN IF EXISTS send_rule;
