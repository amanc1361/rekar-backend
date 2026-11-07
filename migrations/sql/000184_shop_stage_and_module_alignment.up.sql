-- 000184_shop_stage_and_module_alignment
-- مراحل کاری فروشگاه جدید باید به shop_orders متصل باشند؛ customer_orders در
-- migration 170 حذف شده است. همچنین مجوزها و قابلیت تنظیمات فروشگاه آنلاین
-- متعلق به محصول SHOP هستند و صندوق فروشگاهی در STOREFRONT باقی می ماند.

ALTER TABLE shop_orders
    ADD COLUMN IF NOT EXISTS stage_id UUID REFERENCES order_stages (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS shop_orders_stage_idx
    ON shop_orders (tenant_id, stage_id)
    WHERE stage_id IS NOT NULL;

UPDATE permissions
   SET module_code = 'SHOP'
 WHERE code LIKE 'store:storefront:%'
    OR code LIKE 'store:order:%'
    OR code LIKE 'store:payment_gateway:%';

UPDATE module_features
   SET module_code = 'SHOP'
 WHERE feature_code = 'sto.settings';
