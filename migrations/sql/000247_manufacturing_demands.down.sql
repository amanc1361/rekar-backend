DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_demand_allocations)THEN RAISE EXCEPTION 'Demand allocation history exists; retain schema';END IF;END $$;
DROP TABLE production_demand_allocations;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:demand:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:demand:%');
DELETE FROM permissions WHERE code LIKE 'prd:demand:%';
