DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_receipts WHERE output_kind='defective')THEN RAISE EXCEPTION 'Defective output history exists; retain schema';END IF;END $$;
ALTER TABLE production_receipts DROP CONSTRAINT production_receipt_defect_details,DROP COLUMN output_kind,DROP COLUMN defect_type,DROP COLUMN defect_reason;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:defect:record');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:defect:record');
DELETE FROM permissions WHERE code='prd:defect:record';
