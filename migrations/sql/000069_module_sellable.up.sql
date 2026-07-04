-- 000069_module_sellable
-- جدول modules علاوه بر ماژول‌های قابل فروش، ردیف‌های legacy تکراری (SALES, CSH که
-- permissions به آن‌ها ارجاع دارد) و ماژول‌های داخلی سیستم (ADMIN, TENANT, SUBSCRIPTION,
-- MOADIAN, NOTIF, BACKUP, POS, STOREFRONT) را هم نگه می‌دارد.
-- پنل ادمین («کنترل سراسری ماژول‌ها») و محاسبه‌ی entitlements فقط باید ماژول‌های
-- واقعی tenant-facing را ببینند؛ وگرنه ادمین ردیف تکراری (مثلاً «فروش» با کد SALES)
-- را خاموش می‌کند و هیچ اثری نمی‌بیند، چون فرانت‌اند با کد canonical (SAL) کار می‌کند.

ALTER TABLE modules ADD COLUMN IF NOT EXISTS is_sellable BOOLEAN NOT NULL DEFAULT TRUE;

-- فقط ۸ ماژول canonical (همان‌هایی که nav فرانت‌اند و module_features می‌شناسند) قابل فروش‌اند
UPDATE modules
SET is_sellable = (code IN ('ACC','INV','SAL','PURCHASES','TREASURY','PRD','PAY','FA'));
