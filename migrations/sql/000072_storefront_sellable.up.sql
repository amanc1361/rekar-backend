-- 000072_storefront_sellable
-- «فروشگاه آنلاین» (STOREFRONT) باید در پنل «کنترل سراسری ماژول‌ها» دیده شود تا ادمین
-- بتواند آن و زیرمجموعه‌هایش را روشن/خاموش کند. تا پیش از این STOREFRONT به‌عنوان
-- ماژول داخلی با is_sellable=FALSE علامت خورده بود و در لیست ماژول‌های قابل‌فروش نمی‌آمد.
--
-- ۱. STOREFRONT را قابل‌فروش (tenant-facing) می‌کنیم.
-- ۲. نام نمایشی را به «فروشگاه آنلاین» به‌روز می‌کنیم (POS اکنون زیرمجموعه‌ی خزانه است).
-- ۳. زیرمجموعه‌های واقعی فروشگاه را در module_features اضافه می‌کنیم تا در پنل و
--    entitlements قابل کنترل باشند (هم‌راستا با آیتم‌های nav فرانت‌اند).

UPDATE modules SET is_sellable = TRUE, name = 'فروشگاه آنلاین'
WHERE code = 'STOREFRONT';

INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  ('STOREFRONT','sto.settings','تنظیمات فروشگاه',1),
  ('STOREFRONT','sto.orders','سفارش‌ها',2),
  ('STOREFRONT','sto.registers','صندوق‌های فروشگاه',3),
  ('STOREFRONT','sto.shipping','روش‌های ارسال',4),
  ('STOREFRONT','sto.gateways','درگاه‌های پرداخت',5)
ON CONFLICT (feature_code) DO UPDATE
  SET module_code = EXCLUDED.module_code,
      sort_order  = EXCLUDED.sort_order,
      updated_at  = NOW();

-- ۴. STOREFRONT تا امروز اصلاً گیت نمی‌شد (nav بدون moduleCode) و برای همه دیده می‌شد.
--    حالا که ماژول قابل‌فروش و پلن‌پذیر شده، آن را به لیست ماژول‌های همه‌ی پلن‌های موجود
--    اضافه می‌کنیم تا رفتار فعلی (نمایش برای همه) حفظ شود و رگرسیون رخ ندهد؛ ادمین می‌تواند
--    بعداً آن را از پلن‌های دلخواه حذف کند. پلن‌های بدون لیست ماژول (planEmpty) خودبه‌خود همه را روشن دارند.
UPDATE subscription_plans
SET limits = jsonb_set(
      limits,
      '{modules}',
      COALESCE(limits->'modules', '[]'::jsonb) || '["STOREFRONT"]'::jsonb
    )
WHERE jsonb_typeof(limits->'modules') = 'array'
  AND NOT (limits->'modules' ? 'STOREFRONT');
