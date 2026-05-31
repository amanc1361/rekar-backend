-- ════════════════════════════════════════════════════════════════════
-- Migration 000028 DOWN: Remove cash flow support
-- ════════════════════════════════════════════════════════════════════

DROP INDEX IF EXISTS idx_ledger_accounts_cf_category;
DROP INDEX IF EXISTS idx_ledger_accounts_is_cash;

ALTER TABLE ledger_accounts
  DROP COLUMN IF EXISTS cash_flow_category,
  DROP COLUMN IF EXISTS is_cash;
