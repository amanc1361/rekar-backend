DROP TABLE IF EXISTS product_locations;
ALTER TABLE warehouses DROP COLUMN IF EXISTS keeper_name, DROP COLUMN IF EXISTS phone,
    ADD COLUMN IF NOT EXISTS manager_id UUID REFERENCES users(id);
-- مقادیر اضافه‌شده به enum و ستون‌های حذف‌شده برگشت‌پذیر نیستند (داده‌شان عمداً حذف شد).
