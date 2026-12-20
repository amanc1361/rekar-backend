DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_overhead_rules)OR EXISTS(SELECT 1 FROM production_overhead_applications)THEN RAISE EXCEPTION 'Overhead calculation history exists; retain schema';END IF;END $$;
DROP TABLE production_overhead_applications,production_overhead_rules;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:overhead:%');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code LIKE 'prd:overhead:%');
DELETE FROM permissions WHERE code LIKE 'prd:overhead:%';
