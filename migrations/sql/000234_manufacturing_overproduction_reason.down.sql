DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM production_receipts WHERE overproduction_reason<>'') THEN
  RAISE EXCEPTION 'Overproduction explanations exist; retain schema when rolling back application';
 END IF;
END $$;
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:receipt:overproduce');
DELETE FROM user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE code='prd:receipt:overproduce');
DELETE FROM permissions WHERE code='prd:receipt:overproduce';
ALTER TABLE production_receipts DROP COLUMN overproduction_reason;
