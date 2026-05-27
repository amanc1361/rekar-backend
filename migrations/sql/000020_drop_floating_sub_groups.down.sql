-- بازگرداندن جدول floating_sub_groups
CREATE TABLE IF NOT EXISTS floating_sub_groups (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    dimension_type_id UUID NOT NULL REFERENCES dimension_types(id) ON DELETE RESTRICT,
    code              VARCHAR(50) NOT NULL,
    name              VARCHAR(255) NOT NULL,
    description       TEXT,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, dimension_type_id, code)
);
CREATE INDEX IF NOT EXISTS idx_floating_sub_groups_tenant_dim
  ON floating_sub_groups(tenant_id, dimension_type_id);

-- ستون group_id را برمی‌گردانیم
ALTER TABLE floating_subs ADD COLUMN IF NOT EXISTS
    group_id UUID REFERENCES floating_sub_groups(id) ON DELETE SET NULL;
