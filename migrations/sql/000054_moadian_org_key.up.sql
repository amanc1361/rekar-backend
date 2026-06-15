-- ════════════════════════════════════════════════════════════════════
-- 000054 — افزودن کلید عمومی سازمان و شناسه‌ی کلید به تنظیمات مودیان
-- ════════════════════════════════════════════════════════════════════
-- برای رمزنگاری پکت صورتحساب در محیط production، کلید عمومی سازمان امور
-- مالیاتی لازم است (که در فرایند pairing پایانه دریافت می‌شود).

ALTER TABLE moadian_config ADD COLUMN IF NOT EXISTS org_public_key_pem TEXT;
ALTER TABLE moadian_config ADD COLUMN IF NOT EXISTS org_key_id TEXT;
