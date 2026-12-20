DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_order_outputs)THEN RAISE EXCEPTION 'Multiple output history exists; retain schema';END IF;END $$;
ALTER TABLE production_receipts DROP CONSTRAINT production_receipt_output_fk,DROP COLUMN order_output_id,DROP COLUMN allocation_snapshot;
DROP TABLE production_order_outputs;
ALTER TABLE production_orders DROP COLUMN output_allocation_method;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:output:manage');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:output:manage');
DELETE FROM permissions WHERE code='prd:output:manage';
