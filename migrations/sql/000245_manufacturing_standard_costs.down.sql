DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_standard_costs)THEN RAISE EXCEPTION 'Standard cost history exists; retain schema';END IF;END $$;
ALTER TABLE production_orders DROP CONSTRAINT production_orders_standard_tenant_fk,DROP COLUMN standard_cost_id,DROP COLUMN standard_cost_snapshot,DROP COLUMN standard_cost_snapshot_at;
DROP TABLE production_standard_costs;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:standard:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:standard:%');
DELETE FROM permissions WHERE code LIKE 'prd:standard:%';
