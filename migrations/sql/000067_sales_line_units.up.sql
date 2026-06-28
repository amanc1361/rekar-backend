-- 000067_sales_line_units
-- پشتیبانی از واحد فرعی در خطوط فاکتور فروش (فقط برای نمایش/چاپ).
--
-- منطق: quantity و unit_price همچنان به «واحد پایه» ذخیره می‌شوند تا حواله‌ی انبار،
-- موجودی، قیمت تمام‌شده و سند حسابداری بدون تغییر کار کنند.
-- این سه ستون فقط مقدار و واحدی را که کاربر هنگام فروش انتخاب کرده نگه می‌دارند
-- تا روی فاکتور چاپی «۲ کارتن» نمایش داده شود نه «۲۴ عدد».
--
--   quantity (موجود)  = مقدار به واحد پایه = unit_quantity × conversion_factor
--   unit_name         = واحد انتخابی کاربر (خالی = واحد پایه)
--   unit_quantity     = مقدار به واحد انتخابی
--   conversion_factor = ضریب تبدیل واحد انتخابی به واحد پایه

ALTER TABLE sales_document_lines
    ADD COLUMN IF NOT EXISTS unit_name         TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS unit_quantity     NUMERIC(20,4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS conversion_factor NUMERIC(20,6) NOT NULL DEFAULT 1;
