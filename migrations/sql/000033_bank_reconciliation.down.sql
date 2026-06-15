-- ════════════════════════════════════════════════════════════════════
-- Migration 000033 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP TABLE IF EXISTS bank_reconciliations;
DROP TABLE IF EXISTS bank_match_links;
DROP TABLE IF EXISTS bank_transactions;
DROP TABLE IF EXISTS bank_statements;
DROP TABLE IF EXISTS bank_accounts;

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
