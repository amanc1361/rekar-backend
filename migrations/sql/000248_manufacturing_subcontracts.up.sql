CREATE TABLE production_subcontracts(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 contractor_id uuid NOT NULL REFERENCES parties(id),contractor_name text NOT NULL,operation_id uuid,
 mode text NOT NULL CHECK(mode IN('company_materials','contractor_materials')),source_warehouse_id uuid NOT NULL REFERENCES warehouses(id),custody_warehouse_id uuid NOT NULL REFERENCES warehouses(id),
 planned_quantity numeric(18,4)NOT NULL CHECK(planned_quantity>0),description text NOT NULL DEFAULT '',status text NOT NULL DEFAULT 'open'CHECK(status IN('open','completed','cancelled')),
 request_key varchar(200)NOT NULL,payload jsonb NOT NULL,created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,request_key),UNIQUE(tenant_id,production_order_id,id),CHECK(source_warehouse_id<>custody_warehouse_id),
 FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id),FOREIGN KEY(tenant_id,production_order_id,operation_id)REFERENCES production_operations(tenant_id,production_order_id,id)
);
CREATE TABLE production_subcontract_events(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,subcontract_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN('send','return','consume','receive','scrap','shortage','service')),request_key varchar(200)NOT NULL,payload jsonb NOT NULL,
 inventory_transaction_id uuid REFERENCES inventory_transactions(id),source_id uuid,quantities jsonb NOT NULL DEFAULT '[]'::jsonb,
 status text NOT NULL DEFAULT 'posted'CHECK(status IN('posted','reversed')),reason text NOT NULL,created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 reversed_by uuid REFERENCES users(id),reversed_at timestamptz,reverse_reason text,
 UNIQUE(tenant_id,subcontract_id,request_key),FOREIGN KEY(tenant_id,production_order_id,subcontract_id)REFERENCES production_subcontracts(tenant_id,production_order_id,id)
);
CREATE UNIQUE INDEX production_subcontract_source_once ON production_subcontract_events(tenant_id,kind,source_id)WHERE status='posted'AND source_id IS NOT NULL;
CREATE INDEX production_subcontract_events_order_idx ON production_subcontract_events(tenant_id,production_order_id,subcontract_id,created_at);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:subcontract:read','PRD','subcontract','read','مشاهده پیمانکاری و موجودی نزد پیمانکار'),('prd:subcontract:manage','PRD','subcontract','manage','ثبت و تعیین تکلیف پیمانکاری')ON CONFLICT(code)DO NOTHING;
