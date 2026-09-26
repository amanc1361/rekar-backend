-- داده‌های حسابداری قبلی پاک شده‌اند و برگشت‌پذیر نیستند؛ فقط ساختار برمی‌گردد.
DROP TABLE IF EXISTS journal_line_tafsilis;
DROP TABLE IF EXISTS tafsili_accounts;
DROP TABLE IF EXISTS moen_tafsili_types;
DROP TABLE IF EXISTS tafsili_types;
ALTER TABLE ledger_accounts DROP CONSTRAINT IF EXISTS chk_ledger_atr;
ALTER TABLE ledger_accounts DROP COLUMN IF EXISTS rsv, DROP COLUMN IF EXISTS atr;
