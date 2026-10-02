-- 000119_admin_crm
--
-- پنل ادمین پلتفرم:
--   • منبع پیامک هر شرکت (فقط ادمین تعیین می‌کند): platform = از خط و حساب ریکار،
--     own = با provider خود شرکت (دسترسی به تنظیمات provider در بخش شرکت)
--   • حذف کاربر: کاربری که سابقه‌ی ثبت دارد ناشناس می‌شود (deleted_at)
--   • نمایه برای فیلتر و مرتب‌سازی فهرست کاربران

-- قید «پیامک فعال ← provider کامل» فقط برای منبع own درست است؛ منبع روی tenants است و قید
-- جدول تنظیمات آن را نمی‌بیند، پس قاعده در سرویس پیام (فقط برای own) اعمال می‌شود.
ALTER TABLE tenant_messaging_settings DROP CONSTRAINT messaging_sms_ready;

ALTER TABLE tenants ADD COLUMN sms_source VARCHAR(10) NOT NULL DEFAULT 'platform'
    CONSTRAINT tenants_sms_source CHECK (sms_source IN ('platform', 'own'));

ALTER TABLE users ADD COLUMN deleted_at TIMESTAMPTZ;
CREATE INDEX idx_users_last_login ON users (last_login_at DESC NULLS LAST) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_created ON users (created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenants_owner ON tenants (owner_id);
CREATE INDEX IF NOT EXISTS idx_tenant_subscriptions_tenant ON tenant_subscriptions (tenant_id) WHERE is_active;
CREATE INDEX IF NOT EXISTS idx_message_deliveries_channel ON message_deliveries (tenant_id, channel, created_at DESC);
