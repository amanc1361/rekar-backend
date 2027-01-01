-- برگشت 000258_phase2_docshare_support
-- هشدار: برگشت، انقضای لینک‌ها و حالت جلسه‌ها را حذف می‌کند و رفتار
-- پیش از فاز ۲ (لینک بی‌انقضا، پشتیبانی تمام‌اختیار) برمی‌گردد؛ فقط
-- همراه برگشت کد همین فاز اجرا شود.
DROP INDEX IF EXISTS platform_support_sessions_user_active_idx;
DROP INDEX IF EXISTS platform_support_sessions_admin_active_idx;
ALTER TABLE platform_support_sessions DROP CONSTRAINT IF EXISTS platform_support_sessions_write_reason_check;
ALTER TABLE platform_support_sessions DROP CONSTRAINT IF EXISTS platform_support_sessions_mode_check;
ALTER TABLE platform_support_sessions DROP COLUMN IF EXISTS write_reason;
ALTER TABLE platform_support_sessions DROP COLUMN IF EXISTS mode;
ALTER TABLE document_shares DROP COLUMN IF EXISTS expires_at;
