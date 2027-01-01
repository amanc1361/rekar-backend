-- 000257_backup_not_for_sale
-- فاز ۱: پشتیبان‌گیری داخل برنامه ناقص است (بازنویسی کاملش فاز ۷ است) و
-- نباید فروخته یا تبلیغ شود.
--
-- وضعیت seed (000001): modules.is_sellable=FALSE و
-- module_prices.is_purchasable=FALSE / is_core=TRUE / قیمت ۰؛ یعنی از اول
-- در فروشگاه ماژول قابل خرید نبود، ولی با توضیح «تهیه، بازیابی و
-- زمان‌بندی پشتیبان شرکت» در کاتالوگ عمومی لندینگ تبلیغ می‌شد و مدیر
-- پلتفرم می‌توانست از پنل قیمت‌گذاری قابل‌خریدش کند.
--
-- این مایگریشن وضعیت فروش را قفل و توضیح را صادقانه می‌کند و هر انحراف
-- احتمالی در دیتابیس زنده (قابل‌خرید/قیمت‌دار شدن دستی) را برمی‌گرداند.
-- is_active دست نمی‌خورد: ماژول فعال و غیرفروشی یعنی «پایه» و برای همه‌ی
-- شرکت‌ها روشن است (EffectiveModules)؛ خاموش‌کردنش دسترسی فعلی شرکت‌ها
-- را می‌شکست. هیچ داده، مجوز، اشتراک یا overrideای حذف یا تغییر نمی‌کند.
UPDATE modules
SET is_sellable = FALSE,
    price_irr = 0,
    discount_percent = 0,
    description = 'پشتیبان‌گیری داخل برنامه فعلاً به‌صورت کامل ارائه نمی‌شود و جزو امکانات قابل خرید نیست؛ این قابلیت در حال بازنویسی است.'
WHERE code = 'BACKUP';

INSERT INTO module_prices
    (module_code, monthly_price, discount_percent, is_core, is_purchasable, updated_at)
VALUES ('BACKUP', 0, 0, TRUE, FALSE, NOW())
ON CONFLICT (module_code) DO UPDATE SET
    monthly_price = 0,
    discount_percent = 0,
    is_core = TRUE,
    is_purchasable = FALSE,
    updated_at = NOW();
