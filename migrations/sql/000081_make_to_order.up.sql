-- 000074_make_to_order
-- «ساخت بر اساس سفارش» (MTO): فروش کالای سفارشی → سفارش تولید خودکار.
--
-- مثال بنر: کالای «بنر فلکسی» با قیمت‌گذاری مترمربعی و BOM «۱ مترمربع = ۱.۰۵ متر رول فلکسی
-- + ۰.۰۲ لیتر جوهر». فروش ۲×۳ (۶ مترمربع) → سفارش تولید با مقدار ۶ → مصرف ۶.۳ متر رول.
--
-- production_mode روی کالا:
--   'none'      = کالای معمولی (رفتار قبلی؛ فروش مستقیم از موجودی)
--   'on_order'  = با تأیید فاکتور، سفارش تولید خودکار ساخته می‌شود
--   'manual'    = تولیدی است ولی سفارش را کاربر دستی می‌زند
--
-- mto_quantity_source تعیین می‌کند مقدار سفارش تولید از کجا بیاید:
--   'quantity'  = تعداد ردیف فاکتور (کالای شمارشی)
--   'base_units'= مبنای قیمت‌گذاری پارامتری (مساحت/طول/مقدار) — برای بنر
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS production_mode      TEXT NOT NULL DEFAULT 'none',
    ADD COLUMN IF NOT EXISTS mto_quantity_source  TEXT NOT NULL DEFAULT 'quantity';

-- ردیابی دوطرفه: سفارش تولید ← خط فاکتور فروش
ALTER TABLE production_orders
    ADD COLUMN IF NOT EXISTS sales_document_id UUID REFERENCES sales_documents(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS sales_line_id     UUID REFERENCES sales_document_lines(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_production_orders_sales_doc
    ON production_orders(tenant_id, sales_document_id) WHERE sales_document_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_production_orders_sales_line
    ON production_orders(sales_line_id) WHERE sales_line_id IS NOT NULL;
