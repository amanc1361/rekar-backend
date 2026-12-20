-- Routing is optional and independent of BOM; simple production stays unchanged.
CREATE TABLE production_work_centers(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),
 code varchar(50) NOT NULL,name varchar(200) NOT NULL,cost_center_id uuid REFERENCES cost_centers(id),
 daily_minutes numeric(20,4) NOT NULL DEFAULT 480 CHECK(daily_minutes>=0),is_active boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(tenant_id,code),UNIQUE(tenant_id,id)
);
CREATE TABLE production_resources(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),
 work_center_id uuid,code varchar(50) NOT NULL,name varchar(200) NOT NULL,
 resource_type text NOT NULL CHECK(resource_type IN('machine','equipment','line','team')),
 is_active boolean NOT NULL DEFAULT true,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,code),UNIQUE(tenant_id,id),FOREIGN KEY(tenant_id,work_center_id)REFERENCES production_work_centers(tenant_id,id)
);
CREATE TABLE production_routings(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),product_id uuid NOT NULL REFERENCES products(id),
 code varchar(50) NOT NULL,name varchar(200) NOT NULL,version varchar(20) NOT NULL,
 revision_of_id uuid,steps jsonb NOT NULL CHECK(jsonb_typeof(steps)='array'),
 valid_from date,valid_to date,published_at timestamptz,published_by uuid REFERENCES users(id),
 is_active boolean NOT NULL DEFAULT true,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(valid_from IS NULL OR valid_to IS NULL OR valid_to>=valid_from),UNIQUE(tenant_id,code,version),UNIQUE(tenant_id,id),
 FOREIGN KEY(tenant_id,revision_of_id)REFERENCES production_routings(tenant_id,id)
);
CREATE INDEX production_routings_product_idx ON production_routings(tenant_id,product_id);
ALTER TABLE production_orders ADD CONSTRAINT production_orders_tenant_id_unique UNIQUE(tenant_id,id);
ALTER TABLE production_orders ADD COLUMN routing_id uuid,
 ADD COLUMN routing_snapshot jsonb,
 ADD COLUMN routing_snapshot_at timestamptz,
 ADD CONSTRAINT production_orders_routing_tenant_fk FOREIGN KEY(tenant_id,routing_id)REFERENCES production_routings(tenant_id,id);
CREATE TABLE production_operations(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 step_key varchar(50) NOT NULL,sequence integer NOT NULL,specification jsonb NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN('pending','in_progress','on_hold','completed')),
 good_quantity numeric(20,4) NOT NULL DEFAULT 0 CHECK(good_quantity>=0),
 defective_quantity numeric(20,4) NOT NULL DEFAULT 0 CHECK(defective_quantity>=0),
 scrap_quantity numeric(20,4) NOT NULL DEFAULT 0 CHECK(scrap_quantity>=0),
 labor_minutes numeric(20,4) NOT NULL DEFAULT 0 CHECK(labor_minutes>=0),machine_minutes numeric(20,4) NOT NULL DEFAULT 0 CHECK(machine_minutes>=0),
 started_at timestamptz,ended_at timestamptz,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,id),UNIQUE(tenant_id,production_order_id,step_key),UNIQUE(tenant_id,production_order_id,id),
 FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id)
);
CREATE TABLE production_operation_events(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,operation_id uuid NOT NULL,
 request_key varchar(200) NOT NULL,action text NOT NULL CHECK(action IN('start','hold','resume','report','complete','correct')),
 payload jsonb NOT NULL,user_id uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,operation_id,request_key),FOREIGN KEY(tenant_id,production_order_id,operation_id)REFERENCES production_operations(tenant_id,production_order_id,id)
);
CREATE INDEX production_operation_events_order_idx ON production_operation_events(tenant_id,production_order_id,created_at,id);
ALTER TABLE material_issues ADD COLUMN operation_id uuid,
 ADD CONSTRAINT material_issues_operation_order_fk FOREIGN KEY(tenant_id,production_order_id,operation_id)REFERENCES production_operations(tenant_id,production_order_id,id);
ALTER TABLE production_order_costs ADD COLUMN operation_id uuid,
 ADD CONSTRAINT production_costs_operation_order_fk FOREIGN KEY(tenant_id,production_order_id,operation_id)REFERENCES production_operations(tenant_id,production_order_id,id);
CREATE INDEX material_issues_operation_idx ON material_issues(tenant_id,operation_id) WHERE operation_id IS NOT NULL;
INSERT INTO permissions(code,module_code,resource,action,description)VALUES
 ('prd:routing:read','PRD','routing','read','مشاهده مسیر تولید'),('prd:routing:create','PRD','routing','create','ایجاد مسیر و نسخه تولید'),
 ('prd:routing:update','PRD','routing','update','ویرایش پیش‌نویس مسیر تولید'),('prd:routing:publish','PRD','routing','publish','انتشار نسخه مسیر تولید'),
 ('prd:workcenter:read','PRD','workcenter','read','مشاهده مراکز کاری و منابع'),('prd:workcenter:update','PRD','workcenter','update','مدیریت مراکز کاری و منابع'),
 ('prd:operation:read','PRD','operation','read','مشاهده عملیات تولید'),('prd:operation:record','PRD','operation','record','ثبت عملیات و کارکرد تولید') ON CONFLICT(code)DO NOTHING;
