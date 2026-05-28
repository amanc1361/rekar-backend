-- ─────────────────────────────────────────────────────────────────
-- 000021: Platform Admin + Contact Messages
-- پنل صاحب پلتفرم (super admin) جدا از کاربران معمولی
-- ─────────────────────────────────────────────────────────────────

-- جدول ادمین‌های پلتفرم (جدا از users — دسترسی به کل سیستم)
CREATE TABLE IF NOT EXISTS platform_admins (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name     VARCHAR(150) NOT NULL,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- پیام‌های تماس با ما (از فرم لندینگ)
DO $$ BEGIN
    CREATE TYPE contact_status AS ENUM ('new', 'read', 'replied', 'archived');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS contact_messages (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(150) NOT NULL,
    email       VARCHAR(255),
    phone       VARCHAR(20),
    subject     VARCHAR(255),
    message     TEXT NOT NULL,
    status      contact_status NOT NULL DEFAULT 'new',
    admin_note  TEXT,
    ip_address  VARCHAR(64),
    user_agent  TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_contact_messages_status ON contact_messages(status, created_at DESC);

-- ادمین پیش‌فرض: username=admin پسورد=admin@1234 (bcrypt)
-- توصیه: بعد از اولین ورود، پسورد را تغییر دهید
-- هش زیر برای 'admin@1234' است (bcrypt cost 10)
INSERT INTO platform_admins (username, password_hash, full_name)
VALUES (
    'admin',
    '$2b$10$zluHVcTHZK6XepBb71NtjeIjc5Q5O4o.5/xb80ithGZjLCRanzVuS',
    'مدیر پلتفرم'
) ON CONFLICT (username) DO NOTHING;
