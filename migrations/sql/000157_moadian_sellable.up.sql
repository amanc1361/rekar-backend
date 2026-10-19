-- 000157_moadian_sellable
-- «سامانه مالیاتی» ماژول فروشی است (مدل قیمت‌گذاری ماژولی)، نه ماژول پایه‌ی رایگان: پیش‌تر غیرفروشی/پایه علامت خورده بود و
-- دروازه‌ی ماژول آن را برای همه‌ی شرکت‌ها روشن می‌کرد. پیش‌نیاز: «فروشگاه» (صورتحساب‌ها از فاکتورهای فروش ساخته می‌شوند).
-- قیمت را مدیر پلتفرم در پنل قیمت‌گذاری تعیین می‌کند.
UPDATE modules SET is_sellable = TRUE WHERE code = 'MOADIAN';
UPDATE module_prices SET is_core = FALSE, is_purchasable = TRUE, updated_at = NOW() WHERE module_code = 'MOADIAN';
INSERT INTO module_dependencies (module_code, requires)
SELECT 'MOADIAN', 'SAL' WHERE NOT EXISTS (SELECT 1 FROM module_dependencies WHERE module_code = 'MOADIAN' AND requires = 'SAL');
