ALTER TABLE production_receipts ADD COLUMN overproduction_reason text NOT NULL DEFAULT '';
INSERT INTO permissions(code,module_code,resource,action,description)
 VALUES('prd:receipt:overproduce','PRD','receipt','overproduce','ثبت خروجی بیش از مقدار مجاز با علت') ON CONFLICT(code) DO NOTHING;
