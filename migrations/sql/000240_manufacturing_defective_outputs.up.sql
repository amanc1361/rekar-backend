ALTER TABLE production_receipts
 ADD COLUMN output_kind text NOT NULL DEFAULT 'healthy' CHECK(output_kind IN('healthy','defective')),
 ADD COLUMN defect_type text NOT NULL DEFAULT '' CHECK(defect_type IN('','reworkable','irreparable')),
 ADD COLUMN defect_reason text NOT NULL DEFAULT '',
 ADD CONSTRAINT production_receipt_defect_details CHECK((output_kind='healthy'AND defect_type=''AND defect_reason='')OR(output_kind='defective'AND defect_type<>''AND length(trim(defect_reason))>0 AND warehouse_id IS NOT NULL));
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:defect:record','PRD','defect','record','ثبت دریافت محصول معیوب')ON CONFLICT(code)DO NOTHING;
