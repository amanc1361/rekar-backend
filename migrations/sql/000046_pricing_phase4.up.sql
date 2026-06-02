-- ════════════════════════════════════════════════════════════════════
-- Migration 000046: به‌روزرسانی پلن‌ها برای فیچرهای Phase 4
-- ════════════════════════════════════════════════════════════════════
-- اضافه شدن قابلیت‌های جدید به سیستم:
--   - ویزیتورها و POS موبایل (Visitor Portal)
--   - GPS ردیابی ویزیت‌ها
--   - کاتالوگ بصری با عکس
--   - حالت آفلاین (offline-first)
--   - اسکن بارکد
--   - امضای دیجیتال
--   - مدیریت کمیسیون چندعاملی
--
-- پلن‌ها از 3 به 4 افزایش یافت:
--   starter   — کسب‌وکارهای میکرو (تک‌نفره)
--   business  — کسب‌وکارهای کوچک (تا 5 نفر)
--   pro       — کسب‌وکارهای متوسط با ویزیتور (تا 15 نفر)
--   enterprise — بدون محدودیت
-- ════════════════════════════════════════════════════════════════════

-- ۱) Plans جدید/به‌روز شده (idempotent با ON CONFLICT بر روی code)

INSERT INTO subscription_plans (code, name, description, duration_days, price_irr, limits, display_order, is_active) VALUES
(
    'starter',
    'شروع',
    'مناسب کسب‌وکارهای میکرو — حسابداری، فروش، خرید، انبار (تک‌کاربر)',
    30,
    980000,  -- 98هزار تومان ماهانه
    jsonb_build_object(
        'max_users', 1,
        'max_invoices_per_month', 50,
        'max_products', 100,
        'modules', jsonb_build_array('accounting', 'sales', 'purchases', 'inventory', 'treasury'),
        'features', jsonb_build_object(
            'moadiyan', false,
            'advanced_reports', false,
            'visitor_portal', false,
            'gps_tracking', false,
            'visual_catalog', false,
            'offline_mode', false,
            'barcode_scanner', false,
            'digital_signature', false,
            'multi_agent_commission', false,
            'pos_terminals', false,
            'cheque_management', true,
            'manufacturing', false,
            'fixed_assets', false,
            'payroll', false,
            'priority_support', false
        )
    ),
    1,
    true
),
(
    'business',
    'کسب‌وکار',
    'مناسب کسب‌وکارهای کوچک — همه ماژول‌ها + سامانه مؤدیان + POS (تا ۵ کاربر)',
    30,
    2480000,  -- 248هزار تومان
    jsonb_build_object(
        'max_users', 5,
        'max_invoices_per_month', 500,
        'max_products', 2000,
        'modules', jsonb_build_array(
            'accounting', 'sales', 'purchases', 'inventory', 'treasury',
            'payroll', 'fixed_assets', 'manufacturing'
        ),
        'features', jsonb_build_object(
            'moadiyan', true,
            'advanced_reports', true,
            'visitor_portal', false,
            'gps_tracking', false,
            'visual_catalog', true,
            'offline_mode', false,
            'barcode_scanner', true,
            'digital_signature', false,
            'multi_agent_commission', false,
            'pos_terminals', true,
            'cheque_management', true,
            'manufacturing', true,
            'fixed_assets', true,
            'payroll', true,
            'priority_support', false
        )
    ),
    2,
    true
),
(
    'pro',
    'حرفه‌ای',
    'مناسب توزیع‌کنندگان و فروش حضوری — همه چیز + ویزیتور موبایل + ردیابی GPS (تا ۱۵ کاربر)',
    30,
    4980000,  -- 498هزار تومان
    jsonb_build_object(
        'max_users', 15,
        'max_invoices_per_month', 5000,
        'max_products', 10000,
        'max_visitors', 10,
        'modules', jsonb_build_array(
            'accounting', 'sales', 'purchases', 'inventory', 'treasury',
            'payroll', 'fixed_assets', 'manufacturing', 'visitor_portal'
        ),
        'features', jsonb_build_object(
            'moadiyan', true,
            'advanced_reports', true,
            'visitor_portal', true,
            'gps_tracking', true,
            'visual_catalog', true,
            'offline_mode', true,
            'barcode_scanner', true,
            'digital_signature', true,
            'multi_agent_commission', true,
            'pos_terminals', true,
            'cheque_management', true,
            'manufacturing', true,
            'fixed_assets', true,
            'payroll', true,
            'priority_support', false
        )
    ),
    3,
    true
),
(
    'enterprise',
    'سازمانی',
    'بدون محدودیت — مناسب شرکت‌های بزرگ + پشتیبانی اختصاصی + SLA',
    30,
    9980000,  -- 998هزار تومان
    jsonb_build_object(
        'max_users', -1,
        'max_invoices_per_month', -1,
        'max_products', -1,
        'max_visitors', -1,
        'modules', jsonb_build_array(
            'accounting', 'sales', 'purchases', 'inventory', 'treasury',
            'payroll', 'fixed_assets', 'manufacturing', 'visitor_portal'
        ),
        'features', jsonb_build_object(
            'moadiyan', true,
            'advanced_reports', true,
            'visitor_portal', true,
            'gps_tracking', true,
            'visual_catalog', true,
            'offline_mode', true,
            'barcode_scanner', true,
            'digital_signature', true,
            'multi_agent_commission', true,
            'pos_terminals', true,
            'cheque_management', true,
            'manufacturing', true,
            'fixed_assets', true,
            'payroll', true,
            'priority_support', true
        )
    ),
    4,
    true
)
ON CONFLICT (code) DO UPDATE SET
    name        = EXCLUDED.name,
    description = EXCLUDED.description,
    price_irr   = EXCLUDED.price_irr,
    limits      = EXCLUDED.limits,
    display_order = EXCLUDED.display_order,
    is_active   = EXCLUDED.is_active,
    updated_at  = NOW();

-- ۲) پلن قدیمی `basic` را غیرفعال کن (که در migration 017 ساخته شد)
-- چون با `starter` جایگزین می‌شود ولی subscriptionهای فعال آن را با خود نگه می‌دارند
UPDATE subscription_plans
SET is_active = false, updated_at = NOW()
WHERE code = 'basic';
