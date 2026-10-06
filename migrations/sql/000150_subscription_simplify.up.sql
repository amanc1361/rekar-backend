-- 000150_subscription_simplify
--
-- اشتراک ماژولی ساده می‌شود:
--   • تخفیف ثابت هر ماژول (module_prices.discount_percent) روی قیمت دوره اعمال می‌شود.
--   • خرید/اشتراک دائمی و پشتیبانی سالانه حذف (ستون‌های قیمت دائمی/پشتیبانی، پشتیبانی تا، پرداخت با پشتیبانی).
--   • تمدید خودکار حذف (ستون auto_renew).
--   • قیمت/تخفیف سراسری ماژول و زیرمجموعه (modules/module_features) که هیچ‌جا خوانده نمی‌شد حذف.
-- ردیف‌های اشتراک موجود دست نمی‌خورند.

ALTER TABLE module_prices ADD COLUMN IF NOT EXISTS discount_percent NUMERIC(5, 2) NOT NULL DEFAULT 0;
ALTER TABLE module_prices DROP CONSTRAINT IF EXISTS module_prices_discount_percent_chk;
ALTER TABLE module_prices ADD CONSTRAINT module_prices_discount_percent_chk CHECK (discount_percent >= 0 AND discount_percent <= 100);
ALTER TABLE module_prices DROP COLUMN IF EXISTS lifetime_price, DROP COLUMN IF EXISTS annual_support_fee;

ALTER TABLE tenant_subscriptions DROP COLUMN IF EXISTS auto_renew, DROP COLUMN IF EXISTS support_until;
ALTER TABLE subscription_payments DROP COLUMN IF EXISTS with_support;

ALTER TABLE modules DROP COLUMN IF EXISTS price_irr, DROP COLUMN IF EXISTS discount_percent;
ALTER TABLE module_features DROP COLUMN IF EXISTS price_irr, DROP COLUMN IF EXISTS discount_percent;
