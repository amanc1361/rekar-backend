-- ════════════════════════════════════════════════════════════════════
-- Migration 000036 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP VIEW IF EXISTS v_pos_daily_summary;

ALTER TABLE pos_transactions DROP CONSTRAINT IF EXISTS fk_pos_tx_settlement;
DROP TABLE IF EXISTS pos_settlement_items;
DROP TABLE IF EXISTS pos_settlements;
DROP TABLE IF EXISTS pos_transactions;
DROP TABLE IF EXISTS pos_devices;

ALTER TABLE tenant_settings
  DROP COLUMN IF EXISTS pos_receivable_account_id,
  DROP COLUMN IF EXISTS pos_fee_account_id,
  DROP COLUMN IF EXISTS pos_revenue_account_id;

DELETE FROM dimension_types WHERE code = 'pos_device';

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code LIKE 'acc:pos:%'
);
DELETE FROM permissions WHERE code LIKE 'acc:pos:%';

DELETE FROM modules WHERE code = 'POS';
