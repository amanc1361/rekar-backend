-- ─────────────────────────────────────────────────────────────────
-- 000019: گروه‌بندی تفصیلی شناور
-- ─────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS floating_sub_groups (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    dimension_type_id UUID NOT NULL REFERENCES dimension_types(id) ON DELETE RESTRICT,
    code              VARCHAR(20) NOT NULL,
    name              VARCHAR(255) NOT NULL,
    description       TEXT,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, dimension_type_id, code)
);

CREATE INDEX IF NOT EXISTS idx_floating_sub_groups_type
    ON floating_sub_groups(tenant_id, dimension_type_id);

-- Add group_id (nullable) to floating_subs
ALTER TABLE floating_subs
    ADD COLUMN IF NOT EXISTS group_id UUID
        REFERENCES floating_sub_groups(id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS idx_floating_subs_group ON floating_subs(group_id);
