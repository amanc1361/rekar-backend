-- ─────────────────────────────────────────────────────────────────
-- 000023: ماژول تولید — BOM + Production Order + Material Issue + Production Receipt
-- ─────────────────────────────────────────────────────────────────

-- 1) ثبت ماژول
INSERT INTO modules (code, name, description, sort_order)
VALUES ('PRD', 'تولید', 'مدیریت فرمول ساخت، سفارش تولید، حواله مصرف و رسید تولید', 50)
ON CONFLICT (code) DO NOTHING;

-- مجوزها
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
('prd:bom:read',     'PRD', 'bom', 'read',   'مشاهده فرمول‌های ساخت'),
('prd:bom:create',   'PRD', 'bom', 'create', 'ایجاد فرمول ساخت'),
('prd:bom:update',   'PRD', 'bom', 'update', 'ویرایش فرمول ساخت'),
('prd:bom:delete',   'PRD', 'bom', 'delete', 'حذف فرمول ساخت'),
('prd:order:read',   'PRD', 'order', 'read',   'مشاهده سفارش‌های تولید'),
('prd:order:create', 'PRD', 'order', 'create', 'ایجاد سفارش تولید'),
('prd:order:update', 'PRD', 'order', 'update', 'ویرایش سفارش تولید'),
('prd:order:delete', 'PRD', 'order', 'delete', 'حذف سفارش تولید'),
('prd:issue:read',   'PRD', 'issue', 'read',   'مشاهده حواله مصرف'),
('prd:issue:create', 'PRD', 'issue', 'create', 'ایجاد حواله مصرف'),
('prd:issue:post',   'PRD', 'issue', 'update', 'ثبت قطعی حواله مصرف'),
('prd:receipt:read',   'PRD', 'receipt', 'read',   'مشاهده رسید تولید'),
('prd:receipt:create', 'PRD', 'receipt', 'create', 'ایجاد رسید تولید'),
('prd:receipt:post',   'PRD', 'receipt', 'update', 'ثبت قطعی رسید تولید')
ON CONFLICT (code) DO NOTHING;

-- 2) Bill of Materials (فرمول ساخت)
CREATE TABLE bills_of_materials (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    code                VARCHAR(50) NOT NULL,
    name                VARCHAR(200) NOT NULL,
    description         TEXT,
    version             VARCHAR(20) NOT NULL DEFAULT '1.0',
    output_quantity     NUMERIC(20,4) NOT NULL DEFAULT 1 CHECK (output_quantity > 0),
    output_unit         VARCHAR(20) NOT NULL,
    is_default          BOOLEAN NOT NULL DEFAULT FALSE,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX idx_bom_tenant_product ON bills_of_materials(tenant_id, product_id);
CREATE INDEX idx_bom_default ON bills_of_materials(tenant_id, product_id, is_default) WHERE is_default = TRUE;

-- اقلام BOM (مواد ورودی)
CREATE TABLE bom_items (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bom_id              UUID NOT NULL REFERENCES bills_of_materials(id) ON DELETE CASCADE,
    component_product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity            NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    unit                VARCHAR(20) NOT NULL,
    wastage_percent     NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (wastage_percent >= 0 AND wastage_percent <= 100),
    sort_order          INT NOT NULL DEFAULT 0,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_bom_items_bom ON bom_items(bom_id, sort_order);
CREATE INDEX idx_bom_items_tenant ON bom_items(tenant_id);

-- 3) Production Orders (سفارش تولید)
CREATE TYPE production_order_status AS ENUM ('draft', 'in_progress', 'completed', 'cancelled');

CREATE TABLE production_orders (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id          UUID REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    order_no                VARCHAR(50) NOT NULL,
    product_id              UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    bom_id                  UUID NOT NULL REFERENCES bills_of_materials(id) ON DELETE RESTRICT,
    planned_quantity        NUMERIC(20,4) NOT NULL CHECK (planned_quantity > 0),
    produced_quantity       NUMERIC(20,4) NOT NULL DEFAULT 0,
    wasted_quantity         NUMERIC(20,4) NOT NULL DEFAULT 0,
    source_warehouse_id     UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    destination_warehouse_id UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    status                  production_order_status NOT NULL DEFAULT 'draft',
    planned_start_date      DATE,
    planned_end_date        DATE,
    actual_start_date       DATE,
    actual_end_date         DATE,
    total_material_cost     NUMERIC(20,2) NOT NULL DEFAULT 0,
    unit_cost               NUMERIC(20,4) NOT NULL DEFAULT 0,
    notes                   TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, order_no)
);
CREATE INDEX idx_prod_order_tenant_status ON production_orders(tenant_id, status);
CREATE INDEX idx_prod_order_product ON production_orders(tenant_id, product_id);

-- 4) Material Issues (حواله مصرف)
CREATE TYPE material_issue_status AS ENUM ('draft', 'posted', 'cancelled');

CREATE TABLE material_issues (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    production_order_id UUID NOT NULL REFERENCES production_orders(id) ON DELETE RESTRICT,
    issue_no            VARCHAR(50) NOT NULL,
    issue_date          DATE NOT NULL,
    warehouse_id        UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    status              material_issue_status NOT NULL DEFAULT 'draft',
    total_cost          NUMERIC(20,2) NOT NULL DEFAULT 0,
    journal_entry_id    UUID,
    notes               TEXT,
    posted_at           TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, issue_no)
);
CREATE INDEX idx_mat_issue_order ON material_issues(production_order_id);
CREATE INDEX idx_mat_issue_tenant_status ON material_issues(tenant_id, status);

CREATE TABLE material_issue_items (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    issue_id            UUID NOT NULL REFERENCES material_issues(id) ON DELETE CASCADE,
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity            NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    unit                VARCHAR(20) NOT NULL,
    unit_cost           NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_cost          NUMERIC(20,2) NOT NULL DEFAULT 0,
    sort_order          INT NOT NULL DEFAULT 0,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mat_issue_items_issue ON material_issue_items(issue_id, sort_order);

-- 5) Production Receipts (رسید تولید)
CREATE TYPE production_receipt_status AS ENUM ('draft', 'posted', 'cancelled');

CREATE TABLE production_receipts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    production_order_id UUID NOT NULL REFERENCES production_orders(id) ON DELETE RESTRICT,
    receipt_no          VARCHAR(50) NOT NULL,
    receipt_date        DATE NOT NULL,
    warehouse_id        UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    quantity            NUMERIC(20,4) NOT NULL CHECK (quantity > 0),
    wasted_quantity     NUMERIC(20,4) NOT NULL DEFAULT 0,
    unit_cost           NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_cost          NUMERIC(20,2) NOT NULL DEFAULT 0,
    status              production_receipt_status NOT NULL DEFAULT 'draft',
    journal_entry_id    UUID,
    notes               TEXT,
    posted_at           TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, receipt_no)
);
CREATE INDEX idx_prod_receipt_order ON production_receipts(production_order_id);
CREATE INDEX idx_prod_receipt_tenant_status ON production_receipts(tenant_id, status);

-- 6) Trigger: only one default BOM per product
CREATE OR REPLACE FUNCTION enforce_single_default_bom() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.is_default THEN
        UPDATE bills_of_materials
        SET is_default = FALSE
        WHERE tenant_id = NEW.tenant_id
          AND product_id = NEW.product_id
          AND id <> NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER bom_single_default
    BEFORE INSERT OR UPDATE OF is_default ON bills_of_materials
    FOR EACH ROW
    WHEN (NEW.is_default = TRUE)
    EXECUTE FUNCTION enforce_single_default_bom();
