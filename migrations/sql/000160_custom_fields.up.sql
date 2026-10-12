-- 000160_custom_fields
-- فیلدهای اختصاصی اسناد فروشگاه (مثل شماره بارنامه، نام راننده، شماره سفارش): تعریف برای هر شرکت و نوع سند؛ مقدارها
-- برای هر سند در جدول جدا (کلید: نوع و شناسه‌ی سند). در فرم سند وارد و در قالب چاپ نمایش داده می‌شوند.
CREATE TABLE IF NOT EXISTS custom_field_defs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    doc_type   VARCHAR(30) NOT NULL CHECK (doc_type IN ('sale', 'purchase', 'proforma', 'sale_return', 'purchase_return')),
    label      VARCHAR(60) NOT NULL,
    field_type VARCHAR(10) NOT NULL DEFAULT 'text' CHECK (field_type IN ('text', 'number', 'date')),
    sort_order INT NOT NULL DEFAULT 0,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS custom_field_defs_idx ON custom_field_defs (tenant_id, doc_type, sort_order);

CREATE TABLE IF NOT EXISTS document_custom_values (
    tenant_id  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    doc_type   VARCHAR(30) NOT NULL,
    doc_id     UUID NOT NULL,
    vals       JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, doc_type, doc_id)
);

UPDATE permissions SET description = 'طراحی قالب‌های چاپ و تعریف فیلدهای اختصاصی اسناد فروشگاه' WHERE code = 'store:print_template:manage';
