-- 000082_pos_offline_idempotency
-- پشتیبانی از فروش آفلاین صندوق.
--
-- مسئله: وقتی صندوق آفلاین است، فاکتور محلی ثبت و در صف می‌ماند. هنگام
-- بازگشت شبکه صف ارسال می‌شود — ولی اگر پاسخ سرور گم شود (قطعی وسط ارسال)،
-- کلاینت دوباره می‌فرستد و فاکتور تکراری ثبت می‌شود.
--
-- راه‌حل: هر فروش یک شناسه‌ی یکتای تولیدشده در کلاینت (UUID) دارد.
-- سرور با unique index از ثبت دوباره جلوگیری می‌کند و در تلاش دوم
-- همان فروش قبلی را برمی‌گرداند — یعنی ارسال مجدد بی‌خطر است.
--
-- offline_created_at: زمان واقعی فروش در صندوق (نه زمان رسیدن به سرور).
-- برای گزارش‌های شیفت و ترتیب فروش‌ها مهم است.

ALTER TABLE pos_sales
    ADD COLUMN IF NOT EXISTS client_uuid UUID,
    ADD COLUMN IF NOT EXISTS offline_created_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS synced_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS uq_pos_sales_client_uuid
    ON pos_sales(tenant_id, client_uuid) WHERE client_uuid IS NOT NULL;

COMMENT ON COLUMN pos_sales.client_uuid IS 'شناسه‌ی یکتای تولیدشده در صندوق — برای idempotency ارسال مجدد';
COMMENT ON COLUMN pos_sales.offline_created_at IS 'زمان واقعی فروش در صندوق (ممکن است قبل از synced_at باشد)';
