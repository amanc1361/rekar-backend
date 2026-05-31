-- ════════════════════════════════════════════════════════════════════
-- Migration 000032 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP VIEW IF EXISTS v_account_actuals;
DROP TABLE IF EXISTS account_budgets;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:budget:read', 'acc:budget:manage', 'acc:budget:variance'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:budget:read', 'acc:budget:manage', 'acc:budget:variance'
);
