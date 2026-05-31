-- ════════════════════════════════════════════════════════════════════
-- Migration 000031 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP TABLE IF EXISTS fx_revaluation_lines;
DROP TABLE IF EXISTS fx_revaluations;

ALTER TABLE tenant_settings
  DROP COLUMN IF EXISTS rate_source,
  DROP COLUMN IF EXISTS fx_loss_account_id,
  DROP COLUMN IF EXISTS fx_gain_account_id;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:currency:read', 'acc:currency:manage',
    'acc:fx:revaluate', 'acc:fx:settings'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:currency:read', 'acc:currency:manage',
  'acc:fx:revaluate', 'acc:fx:settings'
);
