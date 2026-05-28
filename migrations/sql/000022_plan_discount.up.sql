-- ─────────────────────────────────────────────────────────────────
-- 000022: تخفیف پلن + ساختارمند کردن ماژول‌ها در limits
-- ─────────────────────────────────────────────────────────────────

-- درصد تخفیف روی پلن (0 تا 100) — قیمت نهایی = price_irr * (1 - discount_percent/100)
ALTER TABLE subscription_plans
    ADD COLUMN IF NOT EXISTS discount_percent NUMERIC(5,2) NOT NULL DEFAULT 0
    CHECK (discount_percent >= 0 AND discount_percent <= 100);

-- به‌روزرسانی limits پلن‌های موجود تا شامل آرایه‌ی modules باشند
-- ماژول‌ها: ACC (حسابداری), INV (انبار), SAL (فروش), PRD (تولید), PAY (حقوق), CSH (صندوق/بانک)
UPDATE subscription_plans
SET limits = limits || '{"modules": ["ACC", "SAL", "CSH"]}'::jsonb
WHERE code = 'basic' AND NOT (limits ? 'modules');

UPDATE subscription_plans
SET limits = limits || '{"modules": ["ACC", "INV", "SAL", "PAY", "CSH"]}'::jsonb
WHERE code = 'pro' AND NOT (limits ? 'modules');

UPDATE subscription_plans
SET limits = limits || '{"modules": ["ACC", "INV", "SAL", "PRD", "PAY", "CSH"]}'::jsonb
WHERE code = 'enterprise' AND NOT (limits ? 'modules');
