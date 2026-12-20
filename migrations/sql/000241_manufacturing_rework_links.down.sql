DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_rework_links)THEN RAISE EXCEPTION 'Rework history exists; retain schema';END IF;END $$;
DROP TABLE production_rework_links;
ALTER TABLE production_receipts DROP CONSTRAINT production_receipts_tenant_order_id_unique;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:rework:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:rework:%');
DELETE FROM permissions WHERE code LIKE 'prd:rework:%';
