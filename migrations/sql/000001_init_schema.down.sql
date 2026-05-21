BEGIN;
DROP TABLE IF EXISTS audit_logs, user_permissions, user_roles, role_permissions,
    roles, permissions, tenant_users, tenant_subscriptions, plan_modules, plans,
    modules, fiscal_years, tenant_currencies, tenant_settings, tenants,
    system_currencies, users CASCADE;
COMMIT;
