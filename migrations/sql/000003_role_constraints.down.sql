BEGIN;
ALTER TABLE roles DROP CONSTRAINT IF EXISTS chk_system_role_no_tenant;
DROP INDEX IF EXISTS idx_roles_unique_tenant_name;
DROP INDEX IF EXISTS idx_roles_unique_system_name;
COMMIT;
