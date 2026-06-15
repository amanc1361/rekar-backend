-- ════════════════════════════════════════════════════════════════════
-- 000052 — رفع schema drift: ستون‌های GPS جدول customers
-- ════════════════════════════════════════════════════════════════════
--
-- مشکل: customer_repo.go (customerCols) ستون‌های latitude/longitude را
-- از جدول customers می‌خواند، ولی migration 000042 فقط visit_logs و
-- floating_subs را GPS داده بود — نه customers.
--
-- نتیجه: هر query مشتری (GetByID, Create, Search) با
-- ERROR: column "latitude" does not exist شکست می‌خورد در محیط‌هایی که
-- این ستون دستی اضافه نشده است.
--
-- این migration ستون‌ها را به‌صورت idempotent اضافه می‌کند.

ALTER TABLE customers
    ADD COLUMN IF NOT EXISTS latitude  DECIMAL(10, 7),
    ADD COLUMN IF NOT EXISTS longitude DECIMAL(10, 7);

COMMENT ON COLUMN customers.latitude IS
    'موقعیت جغرافیایی مشتری (اختیاری — برای نقشه ویزیت و مسیریابی)';
COMMENT ON COLUMN customers.longitude IS
    'موقعیت جغرافیایی مشتری (اختیاری)';
