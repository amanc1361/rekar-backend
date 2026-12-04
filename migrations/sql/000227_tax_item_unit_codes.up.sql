-- Item-specific official unit mappings; legacy company unit defaults remain available.
CREATE TABLE tax_item_unit_codes (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    item_type TEXT NOT NULL CHECK (item_type IN ('goods', 'service')),
    item_id UUID NOT NULL,
    unit_name TEXT NOT NULL CHECK (btrim(unit_name) <> ''),
    unit_code VARCHAR(8) NOT NULL CHECK (unit_code ~ '^[0-9]{1,8}$'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, item_type, item_id, unit_name)
);
