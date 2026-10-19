-- 000141_party_reports
-- گزارش‌های طرف حساب (فقط خواندنی): مالی از دفتر حسابداری، تحلیل مشتری از فاکتور و برگشت فروش.
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:party_report:read',       'SAL', 'party_report',       'read', 'گزارش‌های مالی طرف حساب (بدهکار، بستانکار، بی‌حساب، گردش، صورت‌حساب، آخرین معامله)'),
    (gen_random_uuid(), 'store:customer_analytics:read', 'SAL', 'customer_analytics', 'read', 'رده‌بندی و عملکرد مشتریان')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id AND op.code = 'store:party:read'
  JOIN permissions np ON np.code IN ('store:party_report:read', 'store:customer_analytics:read')
ON CONFLICT DO NOTHING;
-- آخرین معامله و فیلتر تاریخ روی منبع سند (یافتن آخرین سند تجاری هر تفصیلی)
CREATE INDEX IF NOT EXISTS idx_journal_entries_source_module ON journal_entries (tenant_id, source_module, entry_date) WHERE source_module IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sale_invoices_party_date ON sale_invoices (tenant_id, party_id, invoice_date);
CREATE INDEX IF NOT EXISTS idx_sale_returns_party_date ON sale_returns (tenant_id, party_id, return_date);
