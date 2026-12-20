-- QC is an independent operational result; this table never changes stock status.
CREATE TABLE production_quality_templates(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),
 code varchar(50) NOT NULL,name varchar(200) NOT NULL,version varchar(20) NOT NULL,
 criteria jsonb NOT NULL CHECK(jsonb_typeof(criteria)='array'),
 created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,code,version),UNIQUE(tenant_id,id)
);
CREATE TABLE production_quality_inspections(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 template_id uuid NOT NULL,template_snapshot jsonb NOT NULL,target_type text NOT NULL CHECK(target_type IN('material','operation','receipt')),
 target_id uuid NOT NULL,target_snapshot jsonb NOT NULL,request_key varchar(200) NOT NULL,payload jsonb NOT NULL,
 measurements jsonb NOT NULL,result text NOT NULL CHECK(result IN('pass','fail')),
 disposition text NOT NULL CHECK(disposition IN('accept','rework','scrap','review')),
 notes text NOT NULL DEFAULT '',inspector_id uuid NOT NULL REFERENCES users(id),inspected_at timestamptz NOT NULL DEFAULT now(),
 approved_by uuid REFERENCES users(id),approved_at timestamptz,
 supersedes_id uuid,UNIQUE(tenant_id,production_order_id,request_key),UNIQUE(tenant_id,production_order_id,id),
 FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id),
 FOREIGN KEY(tenant_id,template_id)REFERENCES production_quality_templates(tenant_id,id),
 FOREIGN KEY(tenant_id,production_order_id,supersedes_id)REFERENCES production_quality_inspections(tenant_id,production_order_id,id)
);
CREATE UNIQUE INDEX production_quality_single_successor ON production_quality_inspections(tenant_id,supersedes_id)WHERE supersedes_id IS NOT NULL;
CREATE INDEX production_quality_order_idx ON production_quality_inspections(tenant_id,production_order_id,inspected_at,id);
CREATE INDEX production_quality_target_idx ON production_quality_inspections(tenant_id,target_type,target_id,inspected_at);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:quality:read','PRD','quality','read','مشاهده بازرسی و معیارهای کیفیت'),
 ('prd:quality:manage','PRD','quality','manage','تعریف نسخه معیارهای کیفیت'),
 ('prd:quality:record','PRD','quality','record','ثبت بازرسی کیفیت'),
 ('prd:quality:approve','PRD','quality','approve','تأیید بازرسی کیفیت')ON CONFLICT(code)DO NOTHING;

INSERT INTO permissions(code,module_code,resource,action,description)VALUES('prd:trace:read','PRD','trace','read','ردیابی مواد و محصولات تولید')ON CONFLICT(code)DO NOTHING;
