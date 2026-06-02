-- ════════════════════════════════════════════════════════════════════
-- Migration 000033 DOWN
-- ════════════════════════════════════════════════════════════════════
-- توجه: bank_accounts و bank_statements متعلق به migration 000015 هستند
-- و نباید حذف شوند؛ فقط افزوده‌های این migration برگردانده می‌شوند.

DROP TABLE IF EXISTS bank_reconciliations;
DROP TABLE IF EXISTS bank_match_links;
DROP TABLE IF EXISTS bank_transactions;

-- برگرداندن تغییرات bank_statements
DROP INDEX IF EXISTS idx_bank_statements_status;
ALTER TABLE bank_statements DROP COLUMN IF EXISTS status;
ALTER TABLE bank_statements DROP COLUMN IF EXISTS source_file_name;
ALTER TABLE bank_statements DROP COLUMN IF EXISTS source;
ALTER TABLE bank_statements ALTER COLUMN created_by SET NOT NULL;
ALTER TABLE bank_statements ALTER COLUMN statement_date SET NOT NULL;

-- برگرداندن تغییرات bank_accounts
DROP INDEX IF EXISTS uq_bank_accounts_tenant_ledger;
DROP INDEX IF EXISTS uq_bank_accounts_tenant_account_number;
ALTER TABLE bank_accounts DROP COLUMN IF EXISTS opening_date;
ALTER TABLE bank_accounts ALTER COLUMN name SET NOT NULL;
ALTER TABLE bank_accounts ALTER COLUMN code SET NOT NULL;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:bank_account:read', 'acc:bank_account:manage',
    'acc:bank_statement:read', 'acc:bank_statement:manage',
    'acc:bank_match:manage', 'acc:bank_reconcile:execute'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:bank_account:read', 'acc:bank_account:manage',
  'acc:bank_statement:read', 'acc:bank_statement:manage',
  'acc:bank_match:manage', 'acc:bank_reconcile:execute'
);
