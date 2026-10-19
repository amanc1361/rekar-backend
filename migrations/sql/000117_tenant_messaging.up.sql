-- 000117_tenant_messaging
--
-- پیامک و ایمیل با provider خود هر شرکت. رمزها و کلیدها با AES-256-GCM
-- (pkg/utils.Encrypt، کلید REKAR_ENCRYPTION_KEY) ذخیره می‌شوند و هرگز به
-- فرانت برنمی‌گردند. گزارش ارسال برای پیگیری و پشتیبانی.

CREATE TABLE tenant_messaging_settings (
    tenant_id          UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    -- پیامک
    sms_enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    sms_provider       VARCHAR(30),
    sms_sender         VARCHAR(30),        -- شماره‌ی خط ارسال
    sms_username       VARCHAR(100),       -- ملی‌پیامک
    sms_secret_enc     TEXT,               -- کلید API یا رمز پنل (رمزنگاری‌شده)
    -- ایمیل (SMTP)
    email_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    smtp_host          VARCHAR(255),
    smtp_port          INT,
    smtp_security      VARCHAR(10),        -- starttls | tls | none
    smtp_username      VARCHAR(255),
    smtp_password_enc  TEXT,
    email_from         VARCHAR(255),
    email_from_name    VARCHAR(100),
    updated_by         UUID,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT messaging_sms_provider CHECK (sms_provider IS NULL OR sms_provider IN ('smsir', 'kavenegar', 'melipayamak')),
    CONSTRAINT messaging_smtp_security CHECK (smtp_security IS NULL OR smtp_security IN ('starttls', 'tls', 'none')),
    CONSTRAINT messaging_sms_ready CHECK (NOT sms_enabled OR (sms_provider IS NOT NULL AND sms_sender IS NOT NULL AND sms_secret_enc IS NOT NULL)),
    CONSTRAINT messaging_email_ready CHECK (NOT email_enabled OR (smtp_host IS NOT NULL AND smtp_port IS NOT NULL AND email_from IS NOT NULL))
);

-- گزارش ارسال (بدون متن کامل پیام؛ فقط خلاصه)
CREATE TABLE message_deliveries (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    channel     VARCHAR(10) NOT NULL CHECK (channel IN ('sms', 'email')),
    provider    VARCHAR(30) NOT NULL,
    recipient   VARCHAR(255) NOT NULL,
    purpose     VARCHAR(40) NOT NULL,      -- test | account_activity | …
    status      VARCHAR(10) NOT NULL CHECK (status IN ('sent', 'failed')),
    error       TEXT,
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_message_deliveries_tenant ON message_deliveries (tenant_id, created_at DESC);
