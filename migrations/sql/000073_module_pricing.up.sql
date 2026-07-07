-- 000073_module_pricing
-- قیمت‌گذاری به‌ازای هر ماژول و زیرماژول (مدل سپیدار).
-- تا پیش از این قیمت فقط روی «پلن» (subscription_plans.price_irr) بود و خودِ ماژول‌ها
-- قیمت نداشتند. حالا هر ماژول و هر زیرمجموعه قیمت مستقل (IRR) + درصد تخفیف می‌گیرد تا
-- بتوان مثل سپیدار ماژول‌ها را تکی فروخت و در صفحهٔ لندینگ قیمت هر ماژول را نشان داد.
-- پلن‌ها و قیمت پلن دست‌نخورده می‌مانند (بستهٔ پیشنهادی با تخفیف).

ALTER TABLE modules
  ADD COLUMN IF NOT EXISTS price_irr BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS discount_percent NUMERIC(5,2) NOT NULL DEFAULT 0;

ALTER TABLE module_features
  ADD COLUMN IF NOT EXISTS price_irr BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS discount_percent NUMERIC(5,2) NOT NULL DEFAULT 0;

COMMENT ON COLUMN modules.price_irr IS 'قیمت پایهٔ ماژول به ریال (۰ = رایگان/شامل پلن)';
COMMENT ON COLUMN modules.discount_percent IS 'درصد تخفیف قیمت ماژول (۰ تا ۱۰۰)';
COMMENT ON COLUMN module_features.price_irr IS 'قیمت افزودنی زیرماژول به ریال (۰ = شامل قیمت ماژول والد)';
COMMENT ON COLUMN module_features.discount_percent IS 'درصد تخفیف قیمت زیرماژول (۰ تا ۱۰۰)';
