-- پلن‌های حذف‌شده برگشت‌پذیر نیستند.
UPDATE module_features SET module_code = 'STOREFRONT'
 WHERE feature_code IN ('sto.orders','sto.gateways','sto.shipping');
DELETE FROM module_dependencies WHERE module_code = 'SHOP';
DELETE FROM module_prices WHERE module_code = 'SHOP';
DELETE FROM tenant_subscriptions WHERE module_code = 'SHOP';
DELETE FROM modules WHERE code = 'SHOP';
UPDATE modules SET name='فروشگاه و صندوق', description='صندوق فروشگاهی، سایت فروش، درگاه پرداخت' WHERE code='STOREFRONT';
