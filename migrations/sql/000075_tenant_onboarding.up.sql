-- 000068_tenant_onboarding
-- راه‌اندازی خودکار و نمای ساده برای کسب‌وکارهای غیرحسابداری.
--
-- business_type: نوع کسب‌وکار که هنگام ثبت‌نام انتخاب می‌شود و تعیین می‌کند
--   کدام کدینگ/تنظیمات به‌صورت خودکار وصل شوند و نمای پیش‌فرض چه باشد.
--   retail=فروشگاه، service=خدماتی، company=شرکت/بازرگانی، manufacturing=تولیدی
-- ui_mode: نمای رابط کاربری. simple=منوی ساده (حسابداری پنهان، مناسب فروشگاه‌دار)،
--   full=نمای کامل (حسابدار حرفه‌ای). کاربر می‌تواند هر زمان سوییچ کند.
-- onboarding_completed_at: زمان اتمام راه‌اندازی خودکار (NULL = هنوز انجام نشده).

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS business_type           TEXT NOT NULL DEFAULT 'company',
    ADD COLUMN IF NOT EXISTS ui_mode                 TEXT NOT NULL DEFAULT 'full',
    ADD COLUMN IF NOT EXISTS onboarding_completed_at TIMESTAMPTZ;

-- برای مستأجرهای موجود که قبلاً کار می‌کرده‌اند، راه‌اندازی انجام‌شده تلقی می‌شود
-- تا wizard برایشان نمایش داده نشود.
UPDATE tenants SET onboarding_completed_at = created_at WHERE onboarding_completed_at IS NULL;
