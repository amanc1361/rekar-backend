-- 000206_tax_moadian_credentials_audit
-- ممیزی بدون ذخیره‌ی مقدار محرمانه؛ فقط نوع تغییر و اثرانگشت عمومی کلید.
CREATE TABLE tax_moadian_settings_audit (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id),
    action          VARCHAR(20) NOT NULL,
    changed_fields  TEXT[] NOT NULL DEFAULT '{}',
    key_fingerprint VARCHAR(64),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_tax_moadian_settings_audit_tenant
    ON tax_moadian_settings_audit (tenant_id, created_at DESC);
