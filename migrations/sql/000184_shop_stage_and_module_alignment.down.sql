UPDATE module_features
   SET module_code = 'STOREFRONT'
 WHERE feature_code = 'sto.settings';

UPDATE permissions
   SET module_code = 'STOREFRONT'
 WHERE code LIKE 'store:storefront:%'
    OR code LIKE 'store:order:%'
    OR code LIKE 'store:payment_gateway:%';

DROP INDEX IF EXISTS shop_orders_stage_idx;
ALTER TABLE shop_orders DROP COLUMN IF EXISTS stage_id;
