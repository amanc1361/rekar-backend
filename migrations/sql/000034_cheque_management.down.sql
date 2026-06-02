-- ════════════════════════════════════════════════════════════════════
-- Migration 000034 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP VIEW IF EXISTS v_upcoming_checks;
DROP TABLE IF EXISTS check_events;
DROP TABLE IF EXISTS checks;

ALTER TABLE tenant_settings
  DROP COLUMN IF EXISTS notes_in_collection_account_id,
  DROP COLUMN IF EXISTS notes_payable_account_id,
  DROP COLUMN IF EXISTS notes_receivable_account_id;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:cheque:read', 'acc:cheque:manage',
    'acc:cheque:operate', 'acc:cheque:delete'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:cheque:read', 'acc:cheque:manage',
  'acc:cheque:operate', 'acc:cheque:delete'
);
