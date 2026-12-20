CREATE TABLE production_standard_costs(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),product_id uuid NOT NULL REFERENCES products(id),bom_id uuid NOT NULL REFERENCES bills_of_materials(id),
 code varchar(50)NOT NULL,name varchar(200)NOT NULL,version varchar(20)NOT NULL,
 material_per_unit numeric(20,4)NOT NULL CHECK(material_per_unit>=0),labor_per_unit numeric(20,4)NOT NULL CHECK(labor_per_unit>=0),overhead_per_unit numeric(20,4)NOT NULL CHECK(overhead_per_unit>=0),
 valid_from date NOT NULL,valid_to date,CHECK(valid_to IS NULL OR valid_to>=valid_from),
 published_at timestamptz,published_by uuid REFERENCES users(id),created_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,code,version),UNIQUE(tenant_id,id)
);
CREATE INDEX production_standard_costs_product_idx ON production_standard_costs(tenant_id,product_id,bom_id,valid_from);
ALTER TABLE production_orders ADD COLUMN standard_cost_id uuid,ADD COLUMN standard_cost_snapshot jsonb,ADD COLUMN standard_cost_snapshot_at timestamptz,
 ADD CONSTRAINT production_orders_standard_tenant_fk FOREIGN KEY(tenant_id,standard_cost_id)REFERENCES production_standard_costs(tenant_id,id);
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:standard:manage','PRD','standard','manage','مدیریت نسخه بهای استاندارد'),('prd:standard:publish','PRD','standard','publish','انتشار نسخه بهای استاندارد')ON CONFLICT(code)DO NOTHING;
