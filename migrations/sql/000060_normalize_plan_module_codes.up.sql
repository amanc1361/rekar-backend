-- 000060_normalize_plan_module_codes
-- یکدست‌سازی کدهای ماژول در پلن‌ها (subscription_plans.limits.modules)
-- پلن‌های قدیمی از کدهای متنی ("accounting") و کوتاه ناهمگون ("CSH") استفاده می‌کردند.
-- این مهاجرت همه را به کد canonical جدول modules که زیرمجموعه (module_features) دارند می‌نگارد:
--   accounting→ACC, sales→SAL, inventory→INV, purchase(s)→PURCHASES,
--   treasury/CSH→TREASURY, manufacturing→PRD, payroll→PAY, fixed_assets→FA
-- نکته: ردیف‌های تکراری modules (SALES, CSH) حذف نمی‌شوند چون جدول permissions
--        هنوز به آن‌ها ارجاع دارد؛ فقط کدهای پلن نرمال می‌شوند.

-- یک تابع کمکی موقت برای نگاشت یک کد
CREATE OR REPLACE FUNCTION _normalize_module_code(c TEXT) RETURNS TEXT AS $$
BEGIN
  RETURN CASE lower(trim(c))
    WHEN 'acc' THEN 'ACC'
    WHEN 'accounting' THEN 'ACC'
    WHEN 'sal' THEN 'SAL'
    WHEN 'sales' THEN 'SAL'
    WHEN 'inv' THEN 'INV'
    WHEN 'inventory' THEN 'INV'
    WHEN 'pur' THEN 'PURCHASES'
    WHEN 'purchase' THEN 'PURCHASES'
    WHEN 'purchases' THEN 'PURCHASES'
    WHEN 'csh' THEN 'TREASURY'
    WHEN 'cash' THEN 'TREASURY'
    WHEN 'treasury' THEN 'TREASURY'
    WHEN 'prd' THEN 'PRD'
    WHEN 'production' THEN 'PRD'
    WHEN 'manufacturing' THEN 'PRD'
    WHEN 'pay' THEN 'PAY'
    WHEN 'payroll' THEN 'PAY'
    WHEN 'fa' THEN 'FA'
    WHEN 'fixed_assets' THEN 'FA'
    WHEN 'fixedassets' THEN 'FA'
    ELSE upper(trim(c))
  END;
END;
$$ LANGUAGE plpgsql;

-- بازنویسی آرایه‌ی modules در هر پلن به‌صورت نرمال‌شده و یکتا (بدون تکرار)
UPDATE subscription_plans sp
SET limits = jsonb_set(
  COALESCE(sp.limits, '{}'::jsonb),
  '{modules}',
  COALESCE(
    (
      SELECT jsonb_agg(DISTINCT _normalize_module_code(m))
      FROM jsonb_array_elements_text(sp.limits->'modules') AS m
    ),
    '[]'::jsonb
  )
)
WHERE sp.limits ? 'modules';

DROP FUNCTION _normalize_module_code(TEXT);
