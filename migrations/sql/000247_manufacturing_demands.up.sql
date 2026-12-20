CREATE TABLE production_demand_allocations(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 source_type text NOT NULL CHECK(source_type IN('sales_order','shop_order')),source_line_id uuid NOT NULL,source_order_id uuid NOT NULL,
 quantity numeric(18,4)NOT NULL CHECK(quantity>0),sequence int NOT NULL,source_snapshot jsonb NOT NULL,
 created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,production_order_id,source_type,source_line_id),FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id)
);
CREATE INDEX production_demands_source_idx ON production_demand_allocations(tenant_id,source_type,source_line_id);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES('prd:demand:read','PRD','demand','read','مشاهده تخصیص تقاضا'),('prd:demand:manage','PRD','demand','manage','مدیریت تخصیص تقاضا به تولید')ON CONFLICT(code)DO NOTHING;
