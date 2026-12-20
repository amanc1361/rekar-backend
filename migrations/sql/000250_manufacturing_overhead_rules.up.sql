CREATE TABLE production_overhead_rules(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),group_code varchar(50)NOT NULL,name varchar(200)NOT NULL,version varchar(20)NOT NULL,
 work_center_id uuid,base text NOT NULL CHECK(base IN('labor_hours','machine_hours','output_quantity','material_quantity','material_value','labor_value','weighted','direct')),
 rate numeric(20,6)NOT NULL CHECK(rate>=0),valid_from date NOT NULL,valid_to date,CHECK(valid_to IS NULL OR valid_to>=valid_from),
 published_at timestamptz,published_by uuid REFERENCES users(id),created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,id),FOREIGN KEY(tenant_id,work_center_id)REFERENCES production_work_centers(tenant_id,id)
);
CREATE UNIQUE INDEX production_overhead_rule_version ON production_overhead_rules(tenant_id,group_code,COALESCE(work_center_id,'00000000-0000-0000-0000-000000000000'::uuid),version);
CREATE TABLE production_overhead_applications(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,rule_id uuid NOT NULL,group_code varchar(50)NOT NULL,work_center_id uuid,
 production_cost_id uuid NOT NULL,base_quantity numeric(24,8)NOT NULL,amount numeric(20,2)NOT NULL,calculation_snapshot jsonb NOT NULL,
 request_key varchar(200)NOT NULL,payload jsonb NOT NULL,status text NOT NULL DEFAULT 'applied'CHECK(status IN('applied','reversed')),
 created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),reversed_by uuid REFERENCES users(id),reversed_at timestamptz,reverse_reason text,
 UNIQUE(tenant_id,production_order_id,request_key),FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id),FOREIGN KEY(tenant_id,rule_id)REFERENCES production_overhead_rules(tenant_id,id),FOREIGN KEY(tenant_id,work_center_id)REFERENCES production_work_centers(tenant_id,id)
);
CREATE UNIQUE INDEX production_overhead_group_once ON production_overhead_applications(tenant_id,production_order_id,group_code,COALESCE(work_center_id,'00000000-0000-0000-0000-000000000000'::uuid))WHERE status='applied';
INSERT INTO permissions(code,module_code,resource,action,description)VALUES('prd:overhead:manage','PRD','overhead','manage','تعریف و انتشار قواعد سربار'),('prd:overhead:apply','PRD','overhead','apply','تخصیص سربار بر مبنای قاعده')ON CONFLICT(code)DO NOTHING;
