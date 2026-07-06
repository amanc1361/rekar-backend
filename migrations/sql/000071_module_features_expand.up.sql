-- 000071_module_features_expand
-- تکمیل کاتالوگ زیرمجموعه‌های ماژول‌ها (module_features).
-- تا پیش از این تنها ۳۰ زیرمجموعه‌ی کلیدی seed شده بود (۲ تا ۵ برای هر ماژول)،
-- در حالی که هر ماژول در محصول ۱۰ تا ۱۷ زیربخش عملیاتی واقعی دارد.
-- این مایگریشن همه‌ی زیرمجموعه‌های واقعی هر ۸ ماژول را اضافه می‌کند (~۷۴ مورد).
--
-- بخش‌هایی مثل POS، سامانه مؤدیان، قیمت‌گذاری و ویزیت به‌عنوان زیرمجموعه‌ی
-- ماژولِ والدشان (خزانه/فروش) اضافه می‌شوند — مطابق مدل گیتینگِ فعلی (۸ ماژول).
--
-- برای ردیف‌های موجود فقط sort_order (ترتیب نمایش) به‌روز می‌شود؛ name و is_active
-- دست‌نخورده می‌مانند تا خاموش‌سازیِ سراسریِ ادمین حفظ شود.

INSERT INTO module_features (module_code, feature_code, name, sort_order) VALUES
  -- ── حسابداری (ACC) ──
  ('ACC','acc.dashboard','داشبورد مالی',1),
  ('ACC','acc.coa','سرفصل‌ها (کدینگ)',2),
  ('ACC','acc.floating_subs','تفصیلی شناور',3),
  ('ACC','acc.cost_centers','مراکز هزینه',4),
  ('ACC','acc.projects','پروژه‌ها',5),
  ('ACC','acc.journal','اسناد حسابداری',6),
  ('ACC','acc.templates','قالب‌های سند',7),
  ('ACC','acc.recurring','اسناد دوره‌ای',8),
  ('ACC','acc.adjusting','تعدیلات پایان دوره',9),
  ('ACC','acc.currencies','ارزها و نرخ تبدیل',10),
  ('ACC','acc.fx','تجدید ارزیابی ارز',11),
  ('ACC','acc.budgets','بودجه‌بندی',12),
  ('ACC','acc.bank','حساب‌های بانکی و مغایرت‌گیری',13),
  ('ACC','acc.reports','گزارش‌های مالی',14),
  ('ACC','acc.fiscal_year','دوره‌های مالی',15),
  ('ACC','acc.import','بارگذاری از اکسل',16),
  ('ACC','acc.numbering','شماره‌گذاری اسناد',17),
  -- ── انبار (INV) ──
  ('INV','inv.dashboard','پیشخوان و هشدارها',1),
  ('INV','inv.products','کالاها',2),
  ('INV','inv.categories','دسته‌بندی‌ها',3),
  ('INV','inv.warehouses','انبارها',4),
  ('INV','inv.documents','اسناد انبار (رسید/حواله)',5),
  ('INV','inv.stock','موجودی و کاردکس',6),
  ('INV','inv.stock_counts','انبارگردانی',7),
  ('INV','inv.reports','گزارش‌های انبار',8),
  ('INV','inv.settings','تنظیمات انبار',9),
  ('INV','inv.import','بارگذاری انبار',10),
  -- ── فروش (SAL) ──
  ('SAL','sal.dashboard','پیشخوان فروش',1),
  ('SAL','sal.customers','مشتریان',2),
  ('SAL','sal.quotes','پیش‌فاکتورها',3),
  ('SAL','sal.orders','سفارش‌های فروش',4),
  ('SAL','sal.invoices','فاکتورهای فروش',5),
  ('SAL','sal.payments','دریافت‌ها',6),
  ('SAL','sal.pricing','قیمت‌گذاری و تخفیف',7),
  ('SAL','sal.agents','ویزیتور و کمیسیون',8),
  ('SAL','sal.visits','ویزیت‌ها',9),
  ('SAL','sal.moadian','سامانه مؤدیان',10),
  ('SAL','sal.reports','گزارش‌های فروش',11),
  ('SAL','sal.settings','تنظیمات فروش',12),
  -- ── خرید (PURCHASES) ──
  ('PURCHASES','pur.suppliers','تأمین‌کنندگان',1),
  ('PURCHASES','pur.invoices','اسناد خرید',2),
  ('PURCHASES','pur.payments','پرداخت‌ها',3),
  ('PURCHASES','pur.reports','گزارش‌های خرید',4),
  ('PURCHASES','pur.settings','تنظیمات خرید',5),
  -- ── خزانه‌داری (TREASURY) ──
  ('TREASURY','tre.cashbox','صندوق‌ها',1),
  ('TREASURY','tre.bank','حساب‌های بانکی',2),
  ('TREASURY','tre.cheques','مدیریت چک',3),
  ('TREASURY','tre.pos','دستگاه‌های POS و کارت‌خوان',4),
  ('TREASURY','tre.transactions','تراکنش‌ها',5),
  ('TREASURY','tre.transfers','انتقال داخلی',6),
  ('TREASURY','tre.reconcile','تطبیق بانکی',7),
  ('TREASURY','tre.settings','تنظیمات خزانه',8),
  -- ── تولید (PRD) ──
  ('PRD','prd.bom','فرمول‌های ساخت (BOM)',1),
  ('PRD','prd.orders','سفارش‌های تولید',2),
  ('PRD','prd.material_issues','حواله‌های مصرف',3),
  ('PRD','prd.receipts','رسیدهای تولید',4),
  ('PRD','prd.costing','بهای تمام‌شده',5),
  ('PRD','prd.reports','گزارش‌های تولید',6),
  ('PRD','prd.settings','تنظیمات تولید',7),
  -- ── حقوق و دستمزد (PAY) ──
  ('PAY','pay.employees','پرسنل',1),
  ('PAY','pay.contracts','احکام استخدام',2),
  ('PAY','pay.calculator','محاسبه‌گر فیش',3),
  ('PAY','pay.periods','دوره‌های حقوقی',4),
  ('PAY','pay.slips','فیش‌های حقوقی',5),
  ('PAY','pay.loans','وام‌ها',6),
  ('PAY','pay.organization','دپارتمان‌ها و سمت‌ها',7),
  ('PAY','pay.reports','گزارش‌های حقوق',8),
  ('PAY','pay.settings','تنظیمات حقوق',9),
  -- ── دارایی‌های ثابت (FA) ──
  ('FA','fa.assets','دارایی‌ها',1),
  ('FA','fa.categories','گروه‌های دارایی',2),
  ('FA','fa.depreciation','استهلاک',3),
  ('FA','fa.disposals','واگذاری دارایی',4),
  ('FA','fa.maintenance','تعمیرات و نگهداری',5),
  ('FA','fa.reports','گزارش‌های دارایی ثابت',6)
ON CONFLICT (feature_code) DO UPDATE
  SET module_code = EXCLUDED.module_code,
      sort_order  = EXCLUDED.sort_order,
      updated_at  = NOW();
