BEGIN;

-- نام نقش در یک tenant باید یکتا باشد
CREATE UNIQUE INDEX IF NOT EXISTS idx_roles_unique_tenant_name
    ON roles(tenant_id, name) WHERE tenant_id IS NOT NULL;

-- نام system role ها (tenant_id IS NULL) باید یکتا باشد
CREATE UNIQUE INDEX IF NOT EXISTS idx_roles_unique_system_name
    ON roles(name) WHERE tenant_id IS NULL AND is_system = true;

-- system role باید tenant_id = NULL داشته باشد و بالعکس
ALTER TABLE roles
    ADD CONSTRAINT chk_system_role_no_tenant
    CHECK ((is_system = true AND tenant_id IS NULL) OR (is_system = false));

COMMIT;
