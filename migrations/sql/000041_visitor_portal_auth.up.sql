-- ════════════════════════════════════════════════════════════════════
-- Migration 000041: Phase 4 — Visitor Portal Authentication
--
-- اعتبارنامه‌های ورود برای visitor agents:
--   - مالک شرکت برای هر agent یک username + password می‌سازد
--   - visitor با این credentials به PWA وارد می‌شود
--   - دسترسی محدود: فقط اقدامات مرتبط با agent خودش
-- ════════════════════════════════════════════════════════════════════

CREATE TABLE IF NOT EXISTS agent_credentials (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id        UUID NOT NULL UNIQUE REFERENCES sales_agents(id) ON DELETE CASCADE,

    username        VARCHAR(50) NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,

    -- وضعیت اعتبار
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at   TIMESTAMPTZ,
    last_login_ip   VARCHAR(45),
    failed_attempts INT NOT NULL DEFAULT 0,
    locked_until    TIMESTAMPTZ,

    -- audit
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    password_changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, username)
);

CREATE INDEX IF NOT EXISTS idx_agent_credentials_active
    ON agent_credentials(tenant_id, username) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_agent_credentials_agent
    ON agent_credentials(agent_id);

COMMENT ON TABLE agent_credentials IS
    'اعتبارنامه‌های ورود برای visitor agents - مالک شرکت برای هر agent یک username/password می‌سازد';
COMMENT ON COLUMN agent_credentials.failed_attempts IS
    'شمارنده تلاش‌های ناموفق پی‌درپی — پس از 5 تلاش، حساب 15 دقیقه قفل می‌شود';
COMMENT ON COLUMN agent_credentials.locked_until IS
    'تاریخ پایان قفل (پس از تلاش‌های ناموفق متعدد)';

-- ──────────────────────────────────────────────────────────────────
-- Visitor sessions: مدیریت توکن‌های فعال visitor
-- (برای revoke دستی توسط مالک، یا تاریخچه‌ی device)
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS agent_sessions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id       UUID NOT NULL REFERENCES sales_agents(id) ON DELETE CASCADE,
    credential_id  UUID NOT NULL REFERENCES agent_credentials(id) ON DELETE CASCADE,

    -- token info
    token_jti      VARCHAR(64) NOT NULL UNIQUE,  -- JWT ID برای revoke

    device_info    TEXT,        -- user-agent string
    ip_address     VARCHAR(45),

    expires_at     TIMESTAMPTZ NOT NULL,
    revoked_at     TIMESTAMPTZ,
    revoked_reason TEXT,

    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_agent_sessions_agent
    ON agent_sessions(tenant_id, agent_id, expires_at)
    WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_agent_sessions_jti
    ON agent_sessions(token_jti) WHERE revoked_at IS NULL;

COMMENT ON TABLE agent_sessions IS
    'جلسه‌های فعال visitor — برای revoke دستی و audit دستگاه‌ها';
