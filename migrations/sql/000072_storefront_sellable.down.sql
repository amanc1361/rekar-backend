-- بازگردانی 000072: STOREFRONT دوباره ماژول داخلی (غیرقابل‌فروش) می‌شود و زیرمجموعه‌هایش حذف می‌شوند.
DELETE FROM module_features
WHERE feature_code IN ('sto.settings','sto.orders','sto.registers','sto.shipping','sto.gateways');

-- STOREFRONT را از لیست ماژول‌های پلن‌ها حذف کن
UPDATE subscription_plans
SET limits = jsonb_set(
      limits,
      '{modules}',
      (limits->'modules') - 'STOREFRONT'
    )
WHERE jsonb_typeof(limits->'modules') = 'array'
  AND (limits->'modules' ? 'STOREFRONT');

UPDATE modules SET is_sellable = FALSE, name = 'فروشگاه و POS'
WHERE code = 'STOREFRONT';
