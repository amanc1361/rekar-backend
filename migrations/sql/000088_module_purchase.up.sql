-- 000088_module_purchase
-- خرید آنلاین ماژول توسط مشتری.
--
-- جریان پرداخت اشتراک از قبل وجود دارد (subscription_payments با درگاه
-- زرین‌پال)، ولی بر اساس plan_id کار می‌کند: یک بسته با یک قیمت.
-- برای خرید ماژولی باید بدانیم کاربر دقیقاً چه سبدی خریده تا بعد از
-- پرداخت موفق، همان ماژول‌ها فعال شوند.
--
-- سبد به‌صورت JSON در خود پرداخت ذخیره می‌شود — نه جدول جدا — چون
-- سبد بعد از پرداخت تغییر نمی‌کند و همیشه یکجا خوانده می‌شود.

ALTER TABLE subscription_payments
    ADD COLUMN IF NOT EXISTS module_cart   JSONB,
    ADD COLUMN IF NOT EXISTS billing_type  VARCHAR(20),
    ADD COLUMN IF NOT EXISTS period_months SMALLINT,
    ADD COLUMN IF NOT EXISTS with_support  BOOLEAN NOT NULL DEFAULT FALSE;

-- plan_id برای خرید ماژولی خالی می‌ماند
ALTER TABLE subscription_payments ALTER COLUMN plan_id DROP NOT NULL;

COMMENT ON COLUMN subscription_payments.module_cart IS
    'سبد ماژول‌های خریداری‌شده: ["INV","SAL"] — برای فعال‌سازی پس از پرداخت';
