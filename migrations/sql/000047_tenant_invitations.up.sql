-- ════════════════════════════════════════════════════════════════════
-- Migration 000047: Tenant invitations
-- ════════════════════════════════════════════════════════════════════
-- پشتیبانی از دعوت کاربر جدید (که هنوز در سیستم نیست).
-- جریان:
--   ۱. مدیر invite می‌فرستد با phone یا email
--   ۲. اگر کاربر در users وجود ندارد → invitation row با token می‌سازیم
--   ۳. SMS/email به کاربر دعوت‌شده ارسال می‌شود
--   ۴. کاربر روی لینک کلیک می‌کند → token را به endpoint می‌فرستد
--   ۵. user جدید با phone/email تأیید می‌شود + رمز عبور می‌گذارد
--   ۶. خودکار عضو tenant می‌شود (با نقش member پیش‌فرض)
--
-- سناریوی حسابدار چندشرکته:
--   اولین دعوت → کاربر ثبت‌نام می‌کند → عضو شرکت اول می‌شود
--   شرکت‌های بعدی → چون phone موجود است، مستقیماً عضو می‌شود (بدون invitation)
-- ════════════════════════════════════════════════════════════════════

CREATE TABLE IF NOT EXISTS tenant_invitations (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    invited_by          UUID         NOT NULL REFERENCES users(id) ON DELETE SET NULL,
    -- حداقل یکی از phone یا email باید باشد (constraint زیر چک می‌کند)
    phone               VARCHAR(20),
    email               VARCHAR(255),
    full_name           VARCHAR(150),
    -- channel: کاربر می‌خواهد با کدام روش دعوت‌نامه را دریافت کند
    channel             VARCHAR(10)  NOT NULL DEFAULT 'sms' CHECK (channel IN ('sms', 'email')),
    -- token یکتای ۶۴ کاراکتری برای URL
    token               VARCHAR(64)  NOT NULL UNIQUE,
    expires_at          TIMESTAMPTZ  NOT NULL,
    accepted_at         TIMESTAMPTZ,
    accepted_by_user_id UUID         REFERENCES users(id) ON DELETE SET NULL,
    revoked_at          TIMESTAMPTZ, -- برای cancel دستی توسط مدیر
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- حداقل یکی از phone یا email باید باشد
    CHECK (phone IS NOT NULL OR email IS NOT NULL),
    -- channel sms نیاز به phone دارد، channel email نیاز به email
    CHECK (
        (channel = 'sms' AND phone IS NOT NULL) OR
        (channel = 'email' AND email IS NOT NULL)
    )
);

-- ایندکس‌ها برای جستجوی سریع
CREATE INDEX IF NOT EXISTS idx_invitations_tenant
    ON tenant_invitations(tenant_id, accepted_at, revoked_at);

CREATE INDEX IF NOT EXISTS idx_invitations_phone
    ON tenant_invitations(phone)
    WHERE phone IS NOT NULL AND accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_invitations_email
    ON tenant_invitations(LOWER(email))
    WHERE email IS NOT NULL AND accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_invitations_token
    ON tenant_invitations(token)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

COMMENT ON TABLE tenant_invitations IS
    'دعوت‌نامه‌ها برای کاربرانی که هنوز در سیستم ثبت‌نام نکرده‌اند';
COMMENT ON COLUMN tenant_invitations.channel IS
    'روش ارسال: sms (با phone) یا email';
COMMENT ON COLUMN tenant_invitations.token IS
    'token یکتای ۶۴ کاراکتری برای لینک دعوت (URL-safe random)';
COMMENT ON COLUMN tenant_invitations.expires_at IS
    'پیش‌فرض ۷ روز بعد از ساخت';
