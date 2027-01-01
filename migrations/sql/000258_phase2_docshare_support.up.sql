-- 000258_phase2_docshare_support
-- فاز ۲: انقضای لینک اشتراک سند + حالت جلسه‌ی پشتیبانی.
-- لینک‌های موجود بی‌صدا نمی‌شکنند: برای هر لینک فعال، انقضا دیرترِ
-- «۳۰ روز پس از ساخت» و «۳۰ روز پس از اجرای این مایگریشن» است؛ یعنی
-- لینک قدیمی دست‌کم ۳۰ روز مهلت گذار دارد و بعد از آن باید دوباره
-- ساخته شود. لینک‌های باطل‌شده همان انقضای ساخت+۳۰ روز را می‌گیرند.
ALTER TABLE document_shares ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
UPDATE document_shares
SET expires_at = CASE
    WHEN revoked_at IS NULL THEN GREATEST(created_at + INTERVAL '30 days', NOW() + INTERVAL '30 days')
    ELSE created_at + INTERVAL '30 days'
END
WHERE expires_at IS NULL;
ALTER TABLE document_shares ALTER COLUMN expires_at SET NOT NULL;
ALTER TABLE document_shares ALTER COLUMN expires_at SET DEFAULT (NOW() + INTERVAL '30 days');

-- جلسه‌ی پشتیبانی: پیش‌فرض فقط‌خواندنی. جلسه‌های فعال موجود (حداکثر
-- ۳۰ دقیقه عمر دارند) فقط‌خواندنی می‌شوند؛ حالت نوشتنی فقط با دلیل
-- جدا و صریح در کد ساخته می‌شود.
ALTER TABLE platform_support_sessions
    ADD COLUMN IF NOT EXISTS mode TEXT NOT NULL DEFAULT 'read_only',
    ADD COLUMN IF NOT EXISTS write_reason TEXT;
ALTER TABLE platform_support_sessions
    DROP CONSTRAINT IF EXISTS platform_support_sessions_mode_check;
ALTER TABLE platform_support_sessions
    ADD CONSTRAINT platform_support_sessions_mode_check
    CHECK (mode IN ('read_only', 'write'));
ALTER TABLE platform_support_sessions
    DROP CONSTRAINT IF EXISTS platform_support_sessions_write_reason_check;
ALTER TABLE platform_support_sessions
    ADD CONSTRAINT platform_support_sessions_write_reason_check
    CHECK (mode <> 'write' OR (write_reason IS NOT NULL AND length(btrim(write_reason)) >= 5));
CREATE INDEX IF NOT EXISTS platform_support_sessions_admin_active_idx
    ON platform_support_sessions (admin_id, expires_at) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS platform_support_sessions_user_active_idx
    ON platform_support_sessions (user_id, expires_at) WHERE ended_at IS NULL;
