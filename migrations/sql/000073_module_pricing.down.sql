-- 000073_module_pricing (down)
ALTER TABLE module_features
  DROP COLUMN IF EXISTS price_irr,
  DROP COLUMN IF EXISTS discount_percent;

ALTER TABLE modules
  DROP COLUMN IF EXISTS price_irr,
  DROP COLUMN IF EXISTS discount_percent;
