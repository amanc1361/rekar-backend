-- 000104_inventory_revision
-- بازبینی ماژول انبار (مرحله‌ی اول):
--
-- ۱. حذف کامل (تصمیم مالک محصول؛ داده‌ی آن‌ها لازم نیست):
--    - products.min_stock_level — گزارش‌ها فقط بر اساس نقطه سفارش‌اند
--    - products.sku — کد کالا نقش شناسه‌ی داخلی را دارد، بارکد برای اسکن
--    - products.valuation_method و جدول valuation_layers — بهای خروج
--      میانگین موزون متحرک برای همه؛ روش دفاتر رسمی همراه اتصال به
--      حسابداری در سطح شرکت تعیین می‌شود؛ گزارش‌ها روش‌های دیگر را از روی
--      تراکنش‌ها حساب می‌کنند. (شاخه‌ی FIFO در ورود از قبل هیچ لایه‌ای
--      نمی‌ساخت.)
--    - warehouses.manager_id — انباردار متن آزاد است و لزوماً کاربر نیست
-- ۲. نه نوع موجودی (پنج مقدار موجود با همان معنا می‌مانند؛ «goods» حالا
--    «کالای آماده‌ی فروش» است) + خدمات، بیرون از انبار
-- ۳. انبار: انباردار و تلفن
-- ۴. موقعیت کالا در انبار

ALTER TABLE products
    DROP COLUMN IF EXISTS min_stock_level,
    DROP COLUMN IF EXISTS sku,
    DROP COLUMN IF EXISTS valuation_method;
DROP TYPE IF EXISTS valuation_method;
DROP TABLE IF EXISTS valuation_layers;

ALTER TYPE product_type ADD VALUE IF NOT EXISTS 'supplies';
ALTER TYPE product_type ADD VALUE IF NOT EXISTS 'spare_parts';
ALTER TYPE product_type ADD VALUE IF NOT EXISTS 'consigned_out';
ALTER TYPE product_type ADD VALUE IF NOT EXISTS 'consigned_in';
ALTER TYPE product_type ADD VALUE IF NOT EXISTS 'other_inventory';

ALTER TABLE warehouses
    DROP COLUMN IF EXISTS manager_id,
    ADD COLUMN IF NOT EXISTS keeper_name VARCHAR(200),
    ADD COLUMN IF NOT EXISTS phone       VARCHAR(30);

-- موقعیت کالا در هر انبار (مثل «قفسه A، ردیف ۳») — یک متن برای هر انبار+کالا
CREATE TABLE IF NOT EXISTS product_locations (
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    product_id   UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    location     VARCHAR(200) NOT NULL CHECK (btrim(location) <> ''),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (warehouse_id, product_id)
);
CREATE INDEX IF NOT EXISTS idx_product_locations_tenant ON product_locations (tenant_id, product_id);
