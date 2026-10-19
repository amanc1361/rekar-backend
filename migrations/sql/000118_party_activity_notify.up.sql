-- 000118_party_activity_notify
--
-- ارسال گردش حساب به طرف حساب‌ها (خریدار/فروشنده با ترجیح پیامک/ایمیل).
-- زمان‌بندی در تنظیمات شرکت: خاموش، با هر گردش، یا خلاصه‌ی روزانه/هفتگی/ماهانه.
-- اجراکننده در Store است؛ گردش و مانده را از قرارداد فقط‌خواندنی Accounting می‌خواند.

ALTER TABLE tenant_messaging_settings
    ADD COLUMN activity_mode    VARCHAR(20) NOT NULL DEFAULT 'off',
    ADD COLUMN activity_hour    SMALLINT    NOT NULL DEFAULT 20,  -- ساعت ارسال خلاصه (وقت تهران)
    ADD COLUMN activity_weekday SMALLINT    NOT NULL DEFAULT 5,   -- روز ارسال خلاصه‌ی هفتگی (۰ = شنبه … ۶ = جمعه)
    ADD CONSTRAINT messaging_activity_mode CHECK (activity_mode IN ('off', 'per_transaction', 'daily', 'weekly', 'monthly')),
    ADD CONSTRAINT messaging_activity_hour CHECK (activity_hour BETWEEN 0 AND 23),
    ADD CONSTRAINT messaging_activity_weekday CHECK (activity_weekday BETWEEN 0 AND 6);

-- نشانگر پیشرفت هر شرکت: گردش‌های پس از این زمان هنوز بررسی نشده‌اند
CREATE TABLE party_activity_state (
    tenant_id      UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    cursor_at      TIMESTAMPTZ NOT NULL,      -- «با هر گردش»: اسناد ثبت/تغییرشده پس از این
    last_period    VARCHAR(20),               -- خلاصه: آخرین دوره‌ی ارسال‌شده (مثلاً 2026-10-02 یا 2026-W40)
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- هر پیام یک بار: سند یا دوره × طرف حساب × کانال
CREATE TABLE party_activity_sent (
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    party_id   UUID NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    notice_key VARCHAR(80) NOT NULL,          -- entry:<id> یا period:<دوره>
    channel    VARCHAR(10) NOT NULL,
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, party_id, notice_key, channel)
);
