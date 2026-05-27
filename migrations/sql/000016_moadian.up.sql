-- ─────────────────────────────────────────────────────────────────
-- 000016: Moadian (سامانه مؤدیان مالیاتی) integration
-- ─────────────────────────────────────────────────────────────────

-- Per-tenant credentials and configuration
CREATE TABLE IF NOT EXISTS moadian_config (
    tenant_id            UUID         PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    economic_code        TEXT,        -- کد اقتصادی
    taxpayer_id          TEXT,        -- شناسه مالیاتی (TIN)
    memory_id            TEXT,        -- شناسه حافظه مالیاتی
    client_id            TEXT,        -- client_id ثبت‌شده در پنل my.tax.gov.ir
    private_key_pem      TEXT,        -- کلید خصوصی RSA/ECDSA (PEM)
    environment          TEXT         NOT NULL DEFAULT 'sandbox',  -- sandbox | production
    base_url             TEXT         NOT NULL DEFAULT 'https://tp.tax.gov.ir',
    is_active            BOOLEAN      NOT NULL DEFAULT FALSE,
    cached_token         TEXT,        -- توکن دسترسی کش شده
    cached_token_expires_at TIMESTAMPTZ,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Submission status type
DO $$ BEGIN
    CREATE TYPE moadian_submission_status AS ENUM (
        'pending',
        'submitted',
        'accepted',
        'rejected',
        'error',
        'cancelled'
    );
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Submission audit log
CREATE TABLE IF NOT EXISTS moadian_submissions (
    id                 UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    sales_document_id  UUID         NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    ino                TEXT         NOT NULL,        -- شناسه منحصر به فرد مالیاتی (22 char)
    irtaxid            TEXT,                          -- شناسه یکتای دریافتی از سامانه
    reference_number   TEXT,                          -- شماره مرجع از سامانه
    status             moadian_submission_status NOT NULL DEFAULT 'pending',
    invoice_type       INT          NOT NULL DEFAULT 1,
    invoice_subtype    INT          NOT NULL DEFAULT 1,
    request_payload    JSONB        NOT NULL DEFAULT '{}'::jsonb,
    response_payload   JSONB        NOT NULL DEFAULT '{}'::jsonb,
    error_code         TEXT,
    error_message      TEXT,
    submitted_at       TIMESTAMPTZ,
    confirmed_at       TIMESTAMPTZ,
    created_by         UUID         REFERENCES users(id),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_moadian_submissions_doc
    ON moadian_submissions(tenant_id, sales_document_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_moadian_submissions_status
    ON moadian_submissions(tenant_id, status, created_at DESC);

-- اضافه کردن فیلدهای موادیان به sales_documents برای lookup سریع
ALTER TABLE sales_documents
    ADD COLUMN IF NOT EXISTS moadian_irtaxid       TEXT,
    ADD COLUMN IF NOT EXISTS moadian_reference     TEXT,
    ADD COLUMN IF NOT EXISTS moadian_status        moadian_submission_status,
    ADD COLUMN IF NOT EXISTS moadian_submitted_at  TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_sales_documents_moadian_status
    ON sales_documents(tenant_id, moadian_status)
    WHERE moadian_status IS NOT NULL;

-- Permissions
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('moadian:config:read',   'MOADIAN', 'config', 'read',   'مشاهده تنظیمات سامانه مؤدیان'),
  ('moadian:config:update', 'MOADIAN', 'config', 'update', 'ویرایش تنظیمات سامانه مؤدیان'),
  ('moadian:submit:read',   'MOADIAN', 'submit', 'read',   'مشاهده ارسال‌های سامانه مؤدیان'),
  ('moadian:submit:create', 'MOADIAN', 'submit', 'create', 'ارسال صورتحساب به سامانه مؤدیان'),
  ('moadian:submit:cancel', 'MOADIAN', 'submit', 'cancel', 'ابطال ارسال در سامانه مؤدیان')
ON CONFLICT (code) DO NOTHING;
