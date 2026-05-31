-- ════════════════════════════════════════════════════════════════════
-- Migration 000026 DOWN: Remove closed FY constraints
-- ════════════════════════════════════════════════════════════════════

DROP TRIGGER IF EXISTS trg_check_je_fy_open_upd ON journal_entries;
DROP TRIGGER IF EXISTS trg_check_je_fy_open ON journal_entries;
DROP FUNCTION IF EXISTS check_je_fy_open();
