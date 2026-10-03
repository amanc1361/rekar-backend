-- 000132_tax_moadian_official
-- اتصال رسمی سامانه مودیان (دستورالعمل RC_TICS.IS_V01): نگاشت کد واحد اندازه‌گیری (mu، از جدول پیوست ۸
-- دستورالعمل صدور صورتحساب الکترونیکی) و سریال صورتحساب هر ارسال (برای taxid/inno؛ در تلاش مجدد ثابت).
CREATE TABLE tax_unit_codes (
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    unit_name  VARCHAR(50) NOT NULL,
    unit_code  VARCHAR(5) NOT NULL CHECK (unit_code ~ '^[0-9]{1,5}$'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, unit_name)
);
ALTER TABLE tax_submissions ADD COLUMN invoice_serial BIGINT;
CREATE UNIQUE INDEX tax_submissions_serial_unique ON tax_submissions (tenant_id, invoice_serial) WHERE invoice_serial IS NOT NULL;
