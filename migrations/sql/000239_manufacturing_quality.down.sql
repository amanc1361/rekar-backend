DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM production_quality_inspections) OR EXISTS(SELECT 1 FROM production_quality_templates)THEN
 RAISE EXCEPTION 'Manufacturing quality history must be preserved; export/migrate before rollback';END IF;
END $$;
DROP TABLE production_quality_inspections;
DROP TABLE production_quality_templates;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE (code LIKE 'prd:quality:%' OR code='prd:trace:read'));
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE (code LIKE 'prd:quality:%' OR code='prd:trace:read'));
DELETE FROM permissions WHERE (code LIKE 'prd:quality:%' OR code='prd:trace:read');
