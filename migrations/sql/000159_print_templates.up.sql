-- 000159_print_templates
-- قالب‌های چاپ شخصی‌سازی‌شده (قالب‌ساز بلوکی): برای هر شرکت، نوع سند و اندازه‌ی کاغذ چند قالب؛ یکی پیش‌فرض.
-- محتوای قالب (بلوک‌ها، ستون‌ها، تم، تصویر مهر/امضا) JSON است؛ صفحه‌بندی و انتقال جمع‌ها همیشه با موتور چاپ.
CREATE TABLE IF NOT EXISTS print_templates (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    doc_type   VARCHAR(30) NOT NULL CHECK (doc_type IN ('sale', 'purchase', 'proforma', 'sale_return', 'purchase_return')),
    paper      VARCHAR(10) NOT NULL CHECK (paper IN ('a4', 'a5', 'receipt')),
    name       VARCHAR(100) NOT NULL,
    config     JSONB NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS print_templates_tenant_idx ON print_templates (tenant_id, doc_type, paper);
-- یک قالب پیش‌فرض برای هر شرکت/نوع سند/کاغذ
CREATE UNIQUE INDEX IF NOT EXISTS print_templates_default_uq ON print_templates (tenant_id, doc_type, paper) WHERE is_default;

INSERT INTO permissions (code, module_code, resource, action, description)
VALUES ('store:print_template:manage', 'SAL', 'print_template', 'manage', 'طراحی و مدیریت قالب‌های چاپ فاکتور و اسناد فروشگاه')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'store:print_template:manage'
 WHERE r.is_system AND r.name = 'admin'
ON CONFLICT DO NOTHING;
