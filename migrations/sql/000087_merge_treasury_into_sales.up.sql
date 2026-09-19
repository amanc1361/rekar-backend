-- 000087_merge_treasury_into_sales
-- ادغام خزانه‌داری در ماژول خرید و فروش.
--
-- دلیل: دریافت از مشتری و پرداخت به تأمین‌کننده از قبل زیر ماژول فروش
-- بودند (/sales/payments و /purchases/payments)، ولی صندوق و بانکی که
-- آن پول در آن می‌نشیند در ماژول جدا بود. یعنی مشتری می‌توانست فاکتور
-- بزند و دریافت ثبت کند ولی صندوقش را نبیند — که بی‌معناست.
--
-- حالا خزانه بخشی از «خرید و فروش» است. مشتری‌ای که فاکتور می‌زند،
-- صندوق و بانک و چکش را هم دارد.

-- اشتراک‌های فعال TRE به SAL منتقل می‌شوند (اگر SAL نداشته باشند)
INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, billing_period,
                                  started_at, expires_at, support_until, is_active, is_trial, price_paid, note)
SELECT ts.tenant_id, 'SAL', ts.billing_type, ts.billing_period,
       ts.started_at, ts.expires_at, ts.support_until, TRUE, ts.is_trial, ts.price_paid,
       'انتقال خودکار از ماژول خزانه‌داری'
FROM tenant_subscriptions ts
WHERE ts.module_code = 'TRE' AND ts.is_active = TRUE
  AND NOT EXISTS (
      SELECT 1 FROM tenant_subscriptions s2
      WHERE s2.tenant_id = ts.tenant_id AND s2.module_code = 'SAL' AND s2.is_active = TRUE
  );

UPDATE tenant_subscriptions SET is_active = FALSE WHERE module_code = 'TRE';
DELETE FROM module_dependencies WHERE module_code = 'TRE' OR requires = 'TRE';
DELETE FROM module_prices WHERE module_code = 'TRE';
UPDATE modules SET is_active = FALSE WHERE code = 'TRE';

-- SAL دیگر شامل خزانه هم هست
UPDATE modules
   SET name = 'خرید و فروش',
       description = 'فاکتور فروش و خرید، مشتریان و تأمین‌کنندگان، دریافت و پرداخت، صندوق و بانک، چک'
 WHERE code = 'SAL';
