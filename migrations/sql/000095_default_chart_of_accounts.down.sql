DROP TRIGGER IF EXISTS trg_setup_tenant_accounting ON tenants;
DROP FUNCTION IF EXISTS setup_new_tenant_accounting();
DROP FUNCTION IF EXISTS wire_module_accounts(UUID);
DROP FUNCTION IF EXISTS seed_default_chart_of_accounts(UUID);
-- سرفصل‌های ساخته‌شده پاک نمی‌شوند: ممکن است روی آن‌ها سند خورده باشد.
