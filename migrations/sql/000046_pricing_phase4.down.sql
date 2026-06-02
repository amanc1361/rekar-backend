-- ════════════════════════════════════════════════════════════════════
-- Migration 000046 DOWN
-- ════════════════════════════════════════════════════════════════════
-- توجه: down این migration فقط plans جدید (starter) را حذف می‌کند
-- و plans قبلی (basic, pro, enterprise) را به حالت قبل برمی‌گرداند.
-- subscriptionهای فعال که به plans جدید متصل هستند نقض می‌شوند،
-- پس down فقط در dev/test باید اجرا شود.

DELETE FROM subscription_plans WHERE code = 'starter';

-- بازگردانی basic
UPDATE subscription_plans
SET is_active = true,
    name      = 'پایه',
    description = 'مناسب کسب‌وکارهای کوچک — فروش، خرید و حسابداری پایه',
    price_irr = 1500000,
    limits    = '{"max_users": 3, "max_invoices_per_month": 100, "treasury": true, "moadiyan": false, "advanced_reports": false}'::jsonb,
    display_order = 1,
    updated_at = NOW()
WHERE code = 'basic';

-- بازگردانی pro
UPDATE subscription_plans
SET name        = 'حرفه‌ای',
    description = 'مناسب کسب‌وکارهای متوسط — همه ماژول‌ها + سامانه مؤدیان + گزارش‌های پیشرفته',
    price_irr   = 3500000,
    limits      = '{"max_users": 10, "max_invoices_per_month": 1000, "treasury": true, "moadiyan": true, "advanced_reports": true}'::jsonb,
    display_order = 2,
    updated_at  = NOW()
WHERE code = 'pro';

-- بازگردانی enterprise
UPDATE subscription_plans
SET price_irr   = 8500000,
    limits      = '{"max_users": -1, "max_invoices_per_month": -1, "treasury": true, "moadiyan": true, "advanced_reports": true, "priority_support": true}'::jsonb,
    display_order = 3,
    updated_at  = NOW()
WHERE code = 'enterprise';

-- business را حذف
DELETE FROM subscription_plans WHERE code = 'business';
