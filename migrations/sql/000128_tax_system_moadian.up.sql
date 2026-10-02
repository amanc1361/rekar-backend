-- 000128_tax_system_moadian
--
-- ماژول «سامانه مالیاتی» (کد ماژول همان MOADIAN): زیرماژول «سامانه مودیان مالیاتی» با صف
-- عمومی (۱۲۷)، تنظیمات اتصال هر شرکت و نگاشت شناسه‌ی مالیاتی کالا/خدمت.
-- ساختار قبلی حذف می‌شود: کلید خصوصی به‌صورت متن ساده ذخیره می‌شد و آدرس API را کاربر وارد
-- می‌کرد (SSRF)، و ارسال‌ها به جدول فروش قدیمی گره خورده بود.

DROP TABLE IF EXISTS moadian_submissions;
DROP TABLE IF EXISTS moadian_config;

UPDATE modules SET name = 'سامانه مالیاتی', description = 'سامانه مودیان مالیاتی، تنظیمات اتصال و فرآیندهای مالیاتی' WHERE code = 'MOADIAN';

-- تنظیمات اتصال هر شرکت؛ کلید خصوصی فقط رمزنگاری‌شده (pkg/utils.Encrypt با REKAR_ENCRYPTION_KEY).
-- آدرس API رسمی از پیکربندی برنامه است، نه ورودی کاربر.
CREATE TABLE tax_moadian_settings (
    tenant_id          UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    memory_id          VARCHAR(20) NOT NULL DEFAULT '',   -- شناسه‌ی یکتای حافظه‌ی مالیاتی
    economic_code      VARCHAR(14) NOT NULL DEFAULT '',   -- کد اقتصادی فروشنده
    private_key_enc    TEXT,                              -- رمزنگاری‌شده؛ هرگز در پاسخ API نیست
    key_fingerprint    VARCHAR(64),                       -- SHA-256 کلید عمومی (برای نمایش)
    certificate_pem    TEXT,                              -- گواهی عمومی (در صورت نیاز سامانه)
    is_active          BOOLEAN NOT NULL DEFAULT FALSE,
    updated_by         UUID,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- شناسه‌ی مالیاتی کالا/خدمت (۱۳ رقمی) — جزئیات سامانه‌ی مالیاتی، نه داده‌ی پایه‌ی فروشگاه
CREATE TABLE tax_item_codes (
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    item_type     VARCHAR(10) NOT NULL,    -- goods | service
    item_id       UUID NOT NULL,           -- گونه‌ی کالا یا خدمت
    tax_item_code VARCHAR(13) NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, item_type, item_id),
    CONSTRAINT tax_item_codes_format CHECK (tax_item_code ~ '^[0-9]{13}$')
);
