-- ════════════════════════════════════════════════════════════════════
-- Migration 000038 DOWN
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE sales_settings
    DROP COLUMN IF EXISTS commission_expense_account_id,
    DROP COLUMN IF EXISTS commission_payable_account_id;

ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS sales_agent_id,
    DROP COLUMN IF EXISTS agent_role_snapshot;

DROP TABLE IF EXISTS visit_logs;
DROP TABLE IF EXISTS marketer_attributions;
DROP TABLE IF EXISTS commissions;
DROP TABLE IF EXISTS commission_rules;
DROP TABLE IF EXISTS sales_agents;

DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions
    WHERE code LIKE 'sales:agent:%'
       OR code LIKE 'sales:commission:%'
       OR code LIKE 'sales:visit:%'
);
DELETE FROM permissions
WHERE code LIKE 'sales:agent:%'
   OR code LIKE 'sales:commission:%'
   OR code LIKE 'sales:visit:%';
