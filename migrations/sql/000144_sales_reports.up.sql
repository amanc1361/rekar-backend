-- 000144_sales_reports
--
-- ۱) ردیف خدمت فاکتور فروش: کارکن انجام‌دهنده و سهم او (Snapshot همان معامله؛ فقط اطلاعات تجاری/تحلیلی — بدون سند حسابداری،
--    خزانه یا حقوق). سهم درصدی = مبلغ خالص ردیف پس از تخفیف ردیف × درصد ÷ ۱۰۰ (مالیات و اضافات/کسورات فاکتور وارد نمی‌شوند).
ALTER TABLE sale_invoice_lines
    ADD COLUMN IF NOT EXISTS performed_by_party_id UUID REFERENCES parties (id),
    ADD COLUMN IF NOT EXISTS employee_share_type VARCHAR(16),
    ADD COLUMN IF NOT EXISTS employee_share_percent NUMERIC(7, 4),
    ADD COLUMN IF NOT EXISTS employee_share_amount NUMERIC(20, 4) NOT NULL DEFAULT 0;
ALTER TABLE sale_invoice_lines
    ADD CONSTRAINT sale_line_employee_share_chk CHECK (
        (employee_share_type IS NULL AND employee_share_amount = 0 AND employee_share_percent IS NULL)
        OR (employee_share_type IN ('percentage', 'fixed_amount') AND performed_by_party_id IS NOT NULL AND line_type = 'service'
            AND employee_share_amount >= 0
            AND (employee_share_type = 'fixed_amount' OR (employee_share_percent BETWEEN 0 AND 100)))),
    ADD CONSTRAINT sale_line_performer_service_chk CHECK (performed_by_party_id IS NULL OR line_type = 'service');
CREATE INDEX IF NOT EXISTS idx_sale_lines_performer ON sale_invoice_lines (performed_by_party_id) WHERE performed_by_party_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sale_lines_service ON sale_invoice_lines (service_id) WHERE service_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sale_lines_variant ON sale_invoice_lines (variant_id) WHERE variant_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_lines_variant ON purchase_invoice_lines (variant_id) WHERE variant_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_party_date ON purchase_invoices (tenant_id, party_id, invoice_date);
CREATE INDEX IF NOT EXISTS idx_purchase_returns_party_date ON purchase_returns (tenant_id, party_id, return_date);

-- ۲) دسترسی گزارش‌های فروش (سود/زیان جدا: بهای واقعی کالا اطلاعات حساس مدیریتی است)
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:sales_report:read',    'SAL', 'sales_report',    'read', 'گزارش‌های فروش کالا، فاکتورها و خریداران'),
    (gen_random_uuid(), 'store:purchase_report:read', 'SAL', 'purchase_report', 'read', 'گزارش‌های خرید، فروشندگان و کالاهای خریداری‌شده'),
    (gen_random_uuid(), 'store:service_report:read',  'SAL', 'service_report',  'read', 'گزارش‌های خدمات و خدمات کارکنان'),
    (gen_random_uuid(), 'store:profit_report:read',   'SAL', 'profit_report',   'read', 'سود/زیان کالای فروش‌رفته (بهای تمام‌شده‌ی واقعی انبار)')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN permissions np ON (op.code = 'store:sale:read' AND np.code IN ('store:sales_report:read', 'store:service_report:read'))
                      OR (op.code = 'store:purchase:read' AND np.code = 'store:purchase_report:read')
                      OR (op.code = 'inv:accounting_report:read' AND np.code = 'store:profit_report:read')
ON CONFLICT DO NOTHING;
