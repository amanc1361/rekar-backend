-- ════════════════════════════════════════════════════════════════════
-- Migration 000040 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP INDEX IF EXISTS idx_commissions_base_status;
ALTER TABLE commissions DROP COLUMN IF EXISTS base;
