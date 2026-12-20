ALTER TABLE production_receipts ADD CONSTRAINT production_receipts_tenant_order_id_unique UNIQUE(tenant_id,production_order_id,id);
CREATE TABLE production_rework_links(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),
 source_order_id uuid NOT NULL,source_receipt_id uuid NOT NULL,rework_order_id uuid NOT NULL,
 quantity numeric(18,4)NOT NULL CHECK(quantity>0),reason text NOT NULL CHECK(length(trim(reason))>0),
 request_key varchar(200)NOT NULL,payload jsonb NOT NULL,
 created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,rework_order_id),UNIQUE(tenant_id,request_key),CHECK(source_order_id<>rework_order_id),
 FOREIGN KEY(tenant_id,source_order_id,source_receipt_id)REFERENCES production_receipts(tenant_id,production_order_id,id),
 FOREIGN KEY(tenant_id,rework_order_id)REFERENCES production_orders(tenant_id,id)
);
CREATE INDEX production_rework_source_idx ON production_rework_links(tenant_id,source_receipt_id);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:rework:read','PRD','rework','read','مشاهده ارتباط دوباره‌کاری'),('prd:rework:create','PRD','rework','create','ایجاد ارتباط دستور دوباره‌کاری')ON CONFLICT(code)DO NOTHING;
