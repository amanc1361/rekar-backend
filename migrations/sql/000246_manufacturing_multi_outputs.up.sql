ALTER TABLE production_orders ADD COLUMN output_allocation_method text NOT NULL DEFAULT 'weighted'CHECK(output_allocation_method IN('quantity','sales_value','nrv','weighted','direct'));
CREATE TABLE production_order_outputs(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 variant_id uuid NOT NULL REFERENCES product_variants(id),role text NOT NULL CHECK(role IN('main','joint','byproduct')),
 planned_quantity numeric(18,4)NOT NULL CHECK(planned_quantity>0),weight numeric(20,6)NOT NULL DEFAULT 1 CHECK(weight>0),
 sales_value numeric(20,4)NOT NULL DEFAULT 0 CHECK(sales_value>=0),finishing_cost numeric(20,4)NOT NULL DEFAULT 0 CHECK(finishing_cost>=0),
 direct_amount numeric(20,2)NOT NULL DEFAULT 0 CHECK(direct_amount>=0),credit_per_unit numeric(20,4)NOT NULL DEFAULT 0 CHECK(credit_per_unit>=0),
 created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(tenant_id,production_order_id,variant_id),UNIQUE(tenant_id,production_order_id,id),
 FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id)
);
CREATE UNIQUE INDEX production_order_one_main_output ON production_order_outputs(tenant_id,production_order_id)WHERE role='main';
ALTER TABLE production_receipts ADD COLUMN order_output_id uuid,ADD COLUMN allocation_snapshot jsonb,
 ADD CONSTRAINT production_receipt_output_fk FOREIGN KEY(tenant_id,production_order_id,order_output_id)REFERENCES production_order_outputs(tenant_id,production_order_id,id);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES('prd:output:manage','PRD','output','manage','مدیریت خروجی‌ها و مبنای تخصیص چندمحصولی')ON CONFLICT(code)DO NOTHING;
