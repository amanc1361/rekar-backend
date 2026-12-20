DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM production_operations) OR EXISTS(SELECT 1 FROM production_routings)
 OR EXISTS(SELECT 1 FROM production_work_centers) OR EXISTS(SELECT 1 FROM production_resources) THEN
  RAISE EXCEPTION 'Routing/operation records exist; retain schema when rolling back application';
 END IF;
END $$;
ALTER TABLE production_order_costs DROP CONSTRAINT production_costs_operation_order_fk,DROP COLUMN operation_id;
ALTER TABLE material_issues DROP CONSTRAINT material_issues_operation_order_fk,DROP COLUMN operation_id;
DROP TABLE production_operation_events,production_operations;
ALTER TABLE production_orders DROP CONSTRAINT production_orders_routing_tenant_fk,DROP COLUMN routing_id,DROP COLUMN routing_snapshot,DROP COLUMN routing_snapshot_at;
DROP TABLE production_routings,production_resources,production_work_centers;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:routing:%' OR code LIKE 'prd:workcenter:%' OR code LIKE 'prd:operation:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:routing:%' OR code LIKE 'prd:workcenter:%' OR code LIKE 'prd:operation:%');
DELETE FROM permissions WHERE code LIKE 'prd:routing:%' OR code LIKE 'prd:workcenter:%' OR code LIKE 'prd:operation:%';
ALTER TABLE production_orders DROP CONSTRAINT production_orders_tenant_id_unique;
