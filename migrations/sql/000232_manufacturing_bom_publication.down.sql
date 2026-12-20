DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM bills_of_materials WHERE published_at IS NOT NULL OR revision_of_id IS NOT NULL) THEN
  RAISE EXCEPTION 'Published BOM versions exist; roll back the application while retaining schema';
 END IF;
END $$;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:bom:publish');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:bom:publish');
DELETE FROM permissions WHERE code='prd:bom:publish';
ALTER TABLE bills_of_materials DROP COLUMN published_at,DROP COLUMN published_by,DROP COLUMN revision_of_id;
