-- 000068_tenant_onboarding (down)
ALTER TABLE tenants
    DROP COLUMN IF EXISTS business_type,
    DROP COLUMN IF EXISTS ui_mode,
    DROP COLUMN IF EXISTS onboarding_completed_at;
