-- 000105_remove_services_from_inventory
-- تصمیم مالک محصول: تعریف خدمات در ماژول انبار نیست (بعداً در ماژول
-- فروشگاه تعریف می‌شود). همه‌چیزِ خدمات از انبار حذف می‌شود، حتی داده:
--   - کالاهای نوع «service» و ردیف‌هایی که به آن‌ها ارجاع دارند (ردیف
--     فاکتور فروش و خرید، سفارش مشتری، سند انبار، حرکت، انبارگردانی، قلم
--     فرمول ساخت). جمع سربرگ اسناد متأثر دوباره محاسبه نمی‌شود.
--   - مقدار «service» از خود نوع product_type
-- اگر خدمتی در سفارش تولید یا صدور مواد آمده باشد (بی‌معنا)، migration با
-- پیام روشن متوقف می‌شود به‌جای حذف زنجیره‌وار اسناد تولید.

CREATE TEMP TABLE _svc ON COMMIT DROP AS
    SELECT id FROM products WHERE product_type = 'service';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM production_orders WHERE product_id IN (SELECT id FROM _svc))
       OR EXISTS (SELECT 1 FROM material_issue_items WHERE product_id IN (SELECT id FROM _svc))
       OR EXISTS (SELECT 1 FROM bills_of_materials b JOIN production_orders o ON o.bom_id = b.id
                   WHERE b.product_id IN (SELECT id FROM _svc)) THEN
        RAISE EXCEPTION 'خدمت در سفارش تولید یا صدور مواد استفاده شده؛ پیش از این migration آن اسناد را اصلاح کنید';
    END IF;
END $$;

DELETE FROM sales_document_lines     WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM purchase_document_lines  WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM customer_order_lines     WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM inventory_document_lines WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM stock_movements          WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM stock_count_lines        WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM bom_items                WHERE component_product_id IN (SELECT id FROM _svc);
DELETE FROM bills_of_materials       WHERE product_id IN (SELECT id FROM _svc);
DELETE FROM products                 WHERE id IN (SELECT id FROM _svc);

-- نوع product_type بدون «service» (Postgres حذف مقدار enum ندارد؛ بازسازی)
ALTER TABLE products ALTER COLUMN product_type DROP DEFAULT;
ALTER TYPE product_type RENAME TO product_type_old;
CREATE TYPE product_type AS ENUM (
    'goods', 'finished_goods', 'semi_finished', 'raw_material', 'supplies',
    'spare_parts', 'consigned_out', 'consigned_in', 'other_inventory'
);
ALTER TABLE products ALTER COLUMN product_type TYPE product_type USING product_type::text::product_type;
ALTER TABLE products ALTER COLUMN product_type SET DEFAULT 'goods';
DROP TYPE product_type_old;
