-- 000107_catalog_wip_and_shortage
--
-- ۱. معین ۱۰۵۱۰ «کالای در جریان ساخت» (وابسته به معین) با تفصیلی وابسته‌ی
--    ۰۰۰۰۰۰۱ به همان نام. کد ۱۰۵۱۰ پیش‌تر «ذخیره کاهش ارزش موجودی‌ها» بود؛
--    آن حساب به ۱۰۵۱۱ منتقل می‌شود. در شرکت‌ها همان ردیف (همان شناسه) کد
--    تازه می‌گیرد تا اسنادی که به «ذخیره» ثبت شده‌اند همان‌جا بمانند.
-- ۲. معین ۷۰۶۰۶ «کسری انبار»: بدون نوع و بدون تفصیلی — هم در کاتالوگ، هم
--    در شرکت‌های موجود (تابع هم‌گام‌سازی فقط کم‌ها را اضافه می‌کند و چیزی
--    حذف نمی‌کند، پس پاک‌سازی صریح لازم است). تفصیلی‌های ردیف‌های سند روی
--    ۷۰۶۰۶ برداشته می‌شوند؛ مبلغ و حساب ردیف دست نمی‌خورد.
-- ۳. قالب‌های سند (موتور ثبت) با همین تغییرات هم‌گام می‌شوند.

-- ── ۱. کاتالوگ: ذخیره ← ۱۰۵۱۱، ۱۰۵۱۰ ← کالای در جریان ساخت ──────────
INSERT INTO coa_default_accounts (code, parent_code, level, name, account_type, nature, atr)
SELECT '10511', parent_code, level, name, account_type, nature, atr FROM coa_default_accounts WHERE code = '10510';
UPDATE coa_default_moen_tafsili_types SET moen_code = '10511' WHERE moen_code = '10510';
UPDATE coa_default_tafsilis           SET moen_code = '10511' WHERE moen_code = '10510';
UPDATE posting_template_lines         SET default_moen_code = '10511' WHERE default_moen_code = '10510';
UPDATE coa_default_accounts SET name = 'کالای در جریان ساخت' WHERE code = '10510';
INSERT INTO coa_default_tafsilis (type_id, moen_code, code, name) VALUES (0, '10510', '0000001', 'کالای در جریان ساخت');

-- ── ۲. کاتالوگ: ۷۰۶۰۶ بدون نوع و تفصیلی ────────────────────────────
UPDATE posting_template_lines SET detail_source = 'none', default_tafsili_id = NULL
 WHERE default_tafsili_id IN (SELECT id FROM coa_default_tafsilis WHERE moen_code = '70606');
DELETE FROM coa_default_moen_tafsili_types WHERE moen_code = '70606';
DELETE FROM coa_default_tafsilis WHERE moen_code = '70606';

-- ── شرکت‌های موجود ─────────────────────────────────────────────────
UPDATE ledger_accounts a SET code = '10511', path = regexp_replace(a.path, '10510$', '10511')
 WHERE a.code = '10510' AND a.level = 2
   AND NOT EXISTS (SELECT 1 FROM ledger_accounts x WHERE x.tenant_id = a.tenant_id AND x.code = '10511');

CREATE TEMP TABLE _shortage ON COMMIT DROP AS
    SELECT id FROM ledger_accounts WHERE code = '70606';
DELETE FROM journal_line_tafsilis
 WHERE line_id IN (SELECT l.id FROM journal_lines l WHERE l.account_id IN (SELECT id FROM _shortage));
DELETE FROM company_posting_overrides
 WHERE tafsili_id IN (SELECT id FROM tafsili_accounts WHERE moen_id IN (SELECT id FROM _shortage));
DELETE FROM tafsili_accounts WHERE moen_id IN (SELECT id FROM _shortage) AND type_id = 0;
DELETE FROM moen_tafsili_types WHERE moen_id IN (SELECT id FROM _shortage);

-- ۱۰۵۱۰ تازه و تفصیلی‌اش (و هر چه از کاتالوگ کم است) برای همه
SELECT seed_default_chart_of_accounts(id) FROM tenants;
