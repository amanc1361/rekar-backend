-- 000140_treasury_entitlements
--
-- خزانه‌داری ماژول مستقل می‌شود (پیش‌تر زیرمجموعه‌ی فروشگاه بود). زیرمجموعه‌ها = گزینه‌های منوی تازه‌ی خزانه.
-- برای اینکه دسترسی شرکت‌های فعلی قطع نشود، به هر شرکتی که «فروشگاه» فعال دارد خزانه‌داری با همان شرایط
-- اشتراک فروشگاهش داده می‌شود؛ از این پس خزانه جداگانه قابل خرید است (و در دوره‌ی آزمایشی شرکت‌های تازه می‌آید).

UPDATE modules SET is_active = TRUE, is_sellable = TRUE,
       description = 'حساب‌های نقدی، قبض دریافت و پرداخت، چک، انتقال وجه داخلی، تطبیق بانکی و گزارش‌های خزانه'
 WHERE code = 'TREASURY';
UPDATE module_prices SET is_purchasable = TRUE, is_core = FALSE WHERE module_code = 'TREASURY';

-- زیرمجموعه‌های بی‌منو
DELETE FROM tenant_module_overrides WHERE feature_code IN ('tre.cashbox', 'tre.bank', 'tre.transactions', 'tre.settings');
DELETE FROM module_features WHERE feature_code IN ('tre.cashbox', 'tre.bank', 'tre.transactions', 'tre.settings');

INSERT INTO module_features (module_code, feature_code, name, description, sort_order, is_active)
SELECT 'TREASURY', x.f, x.n, x.d, 0, TRUE FROM (VALUES
    ('tre.dashboard', 'داشبورد خزانه‌داری', 'مانده‌ها، چک‌های نزدیک سررسید و تطبیق‌های باز'),
    ('tre.accounts',  'حساب‌های نقدی',      'تعریف حساب‌های بانکی، صندوق‌ها و تنخواه‌ها'),
    ('tre.receipts',  'قبض دریافت',         'ثبت قبض دریافت (نقد، کارت‌خوان، حواله، چک)'),
    ('tre.payments',  'قبض پرداخت',         'ثبت قبض پرداخت (بانک، نقد، تنخواه، صدور و خرج چک)'),
    ('tre.vouchers',  'مدیریت قبض‌ها',      'جست‌وجو، چاپ و ابطال قبض‌ها'),
    ('tre.reports',   'گزارش‌های خزانه',     'گزارش‌های چک، قبض، انتقال، گردش و نقدینگی')) AS x(f, n, d)
WHERE NOT EXISTS (SELECT 1 FROM module_features WHERE feature_code = x.f);

UPDATE module_features SET name = 'چک‌ها', description = 'چک‌های دریافتی و صادره، عملیات و پیامک سررسید' WHERE feature_code = 'tre.cheques';
UPDATE module_features SET name = 'انتقال وجه داخلی', description = 'جابه‌جایی وجه بین حساب‌های نقدی شرکت' WHERE feature_code = 'tre.transfers';
UPDATE module_features SET name = 'تطبیق بانکی', description = 'تطبیق صورتحساب بانک با دفتر و مغایرت‌ها' WHERE feature_code = 'tre.reconcile';

UPDATE module_features mf SET sort_order = x.s FROM (VALUES
    ('tre.dashboard', 1), ('tre.accounts', 2), ('tre.receipts', 3), ('tre.payments', 4), ('tre.vouchers', 5), ('tre.cheques', 6),
    ('tre.transfers', 7), ('tre.reconcile', 8), ('tre.reports', 9), ('tre.pos', 10)) AS x(f, s)
 WHERE mf.feature_code = x.f;

-- اعطای خزانه به شرکت‌های دارای «فروشگاه» فعال (همان شرایط اشتراک)
INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, price_paid, billing_period,
                                  support_until, is_trial, auto_renew, note)
SELECT DISTINCT ON (s.tenant_id) s.tenant_id, 'TREASURY', s.billing_type, NOW(), s.expires_at, TRUE, 0, s.billing_period,
       s.support_until, s.is_trial, s.auto_renew, 'اعطای خودکار هنگام جداسازی خزانه‌داری از فروشگاه'
  FROM tenant_subscriptions s
 WHERE s.module_code = 'SAL' AND s.is_active AND (s.expires_at IS NULL OR s.expires_at > NOW())
   AND NOT EXISTS (SELECT 1 FROM tenant_subscriptions t WHERE t.tenant_id = s.tenant_id AND t.module_code = 'TREASURY'
                    AND t.is_active AND (t.expires_at IS NULL OR t.expires_at > NOW()))
 ORDER BY s.tenant_id, s.expires_at DESC NULLS FIRST;
