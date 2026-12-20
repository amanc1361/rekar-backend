DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_subcontracts)THEN RAISE EXCEPTION 'Subcontract history exists; retain schema';END IF;END $$;
DROP TABLE production_subcontract_events,production_subcontracts;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:subcontract:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:subcontract:%');
DELETE FROM permissions WHERE code LIKE 'prd:subcontract:%';
