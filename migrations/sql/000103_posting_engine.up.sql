-- 000103_posting_engine
-- موتور ثبت سند حسابداری (Accounting Posting Engine) و زیرساخت آن.
--
-- ۱. کاتالوگ سراسری کدینگ پیش‌فرض: قالب‌های ثبت سند سراسری‌اند و نباید به
--    حساب یک شرکت خاص اشاره کنند. به کاتالوگ اشاره می‌کنند و برای هر شرکت
--    از روی «کد» (که در ریکار ثابت و غیرقابل‌تغییر است) به حساب واقعی همان
--    شرکت resolve می‌شوند. تابع seed هم حالا از همین کاتالوگ می‌خواند —
--    یک منبع واحد برای کدینگ پیش‌فرض.
-- ۲. دوره‌ی مالی (fiscal_years، در UI «دوره مالی»): طول دلخواه از قبل
--    پشتیبانی می‌شد؛ ولی دوره‌های هم‌پوشان مجاز بودند. حالا با trigger در
--    دیتابیس منع می‌شوند.
-- ۳. جدول‌های موتور: نوع سند، فیلدهای ثبت، قرارداد، ردیف‌های قالب،
--    override هر شرکت.
-- ۴. ردیابی مبدأ روی سند و idempotency با قید یکتا.
--
-- عمداً هیچ نوع سند، فیلد یا قالبی seed نمی‌شود؛ موتور با صفر قالب سالم است.

-- ═══ ۱. کاتالوگ کدینگ پیش‌فرض ═══════════════════════════════════════════
CREATE TABLE coa_default_accounts (
    code         VARCHAR(10) PRIMARY KEY,
    parent_code  VARCHAR(10) REFERENCES coa_default_accounts(code),
    level        SMALLINT NOT NULL CHECK (level BETWEEN 0 AND 2),
    name         VARCHAR(255) NOT NULL,
    account_type account_type_enum,          -- فقط گروه؛ کل و معین از والد
    nature       account_nature_enum,        -- فقط گروه
    atr          SMALLINT CHECK (atr BETWEEN 1 AND 3), -- فقط کل
    CHECK ((level = 0) = (parent_code IS NULL)),
    CHECK ((level = 0) = (account_type IS NOT NULL))
);

CREATE TABLE coa_default_moen_tafsili_types (
    moen_code VARCHAR(10) NOT NULL REFERENCES coa_default_accounts(code),
    type_id   SMALLINT NOT NULL REFERENCES tafsili_types(id),
    PRIMARY KEY (moen_code, type_id)
);

CREATE TABLE coa_default_tafsilis (
    id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    type_id   SMALLINT NOT NULL REFERENCES tafsili_types(id),
    moen_code VARCHAR(10) REFERENCES coa_default_accounts(code),
    code      VARCHAR(7) NOT NULL,
    name      VARCHAR(255) NOT NULL,
    CHECK ((type_id = 0) = (moen_code IS NOT NULL))
);
CREATE UNIQUE INDEX uq_coa_default_tafsili_dep   ON coa_default_tafsilis (moen_code, code) WHERE moen_code IS NOT NULL;
CREATE UNIQUE INDEX uq_coa_default_tafsili_typed ON coa_default_tafsilis (code) WHERE moen_code IS NULL;

INSERT INTO coa_default_accounts (code, parent_code, level, name, account_type, nature)
SELECT v.code, NULL, 0, v.name, v.atype::account_type_enum, v.nature::account_nature_enum
  FROM (VALUES
('1', 'دارایی‌های جاری', 'asset', 'debit'),
            ('2', 'دارایی‌های غیرجاری', 'asset', 'debit'),
            ('3', 'بدهی‌های جاری', 'liability', 'credit'),
            ('4', 'بدهی‌های غیرجاری', 'liability', 'credit'),
            ('5', 'حقوق صاحبان سهام', 'equity', 'credit'),
            ('6', 'درآمدها', 'revenue', 'credit'),
            ('7', 'هزینه‌ها', 'expense', 'debit'),
            ('8', 'حساب‌های کنترلی', 'control', 'debit'),
            ('9', 'حساب‌های انتظامی', 'memorandum', 'debit')
  ) AS v(code, name, atype, nature);

INSERT INTO coa_default_accounts (code, parent_code, level, name, atr)
SELECT v.code, v.grp, 1, v.name, v.atr
  FROM (VALUES
('101', '1', 'وجوه نقد', 2),
            ('102', '1', 'سرمایه گذاری های کوتاه مدت', 2),
            ('103', '1', 'حساب ها واسناد دریافتنی تجاری', 2),
            ('104', '1', 'سایر حساب ها واسناد دریافتنی', 2),
            ('105', '1', 'موجودی مواد و کالا', 2),
            ('106', '1', 'سفارشات و پیش پرداخت ها', 2),
            ('201', '2', 'دارایی های ثابت مشهود', 2),
            ('202', '2', 'دارایی های ثابت نامشهود', 2),
            ('203', '2', 'سرمایه گذاری های بلند مدت', 2),
            ('204', '2', 'سایر دارایی ها', 2),
            ('301', '3', 'حساب ها و اسناد پرداختنی تجاری', 3),
            ('302', '3', 'سایر حساب ها و اسناد پرداختنی', 3),
            ('303', '3', 'پیش دریافت ها', 3),
            ('304', '3', 'ذخیره مالیات', 1),
            ('401', '4', 'تسهیلات مالی پرداختنی', 3),
            ('402', '4', 'ذخیره مزایای پایان خدمت کارکنان', 3),
            ('501', '5', 'سرمایه', 3),
            ('502', '5', 'سود (زیان) انباشته', 1),
            ('503', '5', 'اندوخته ها', 3),
            ('601', '6', 'خالص فروش و ارائه خدمات', 3),
            ('602', '6', 'سایر در آمدهای عملیاتی', 3),
            ('603', '6', 'سایر درآمدهای غیر عملیاتی', 3),
            ('701', '7', 'بهای تمام شده کالای فروش رفته و خدمات', 2),
            ('702', '7', 'هزینه های تولیدی', 2),
            ('703', '7', 'هزینه های اداری و تشکیلاتی', 2),
            ('704', '7', 'هزینه های توزیع و فروش', 2),
            ('705', '7', 'هزینه های مالی', 2),
            ('706', '7', 'سایر هزینه های عملیاتی', 2),
            ('707', '7', 'سایر هزینه های غیر عملیاتی', 2),
            ('801', '8', 'کنترل سایر هزینه های قابل تسهیم', 1),
            ('802', '8', 'کنترل هزینه حقوق و دستمزد و مزایا', 1),
            ('809', '8', 'حساب‌های تراز افتتاحیه و اختتامیه', 1),
            ('901', '9', 'حسابهای انتظامی', 1),
            ('902', '9', 'طرف حسابهای انتظامی', 1)
  ) AS v(code, grp, name, atr);

INSERT INTO coa_default_accounts (code, parent_code, level, name)
SELECT v.code, v.kol, 2, v.name
  FROM (VALUES
('10101', '101', 'بانک'),
            ('10102', '101', 'صندوق'),
            ('10103', '101', 'تنخواه گردان'),
            ('10201', '102', 'سرمایه گذاری های کوتاه مدت متفرقه'),
            ('10202', '102', 'مشارکت های مالی کوتاه مدت'),
            ('10301', '103', 'بدهکاران تجاری'),
            ('10302', '103', 'چک های دریافتنی تجاری'),
            ('10303', '103', 'چک های دریافتنی در جریان وصول تجاری'),
            ('10304', '103', 'چک های دریافتنی برگشتی تجاری'),
            ('10305', '103', 'ذخیره مطالبات مشکوک الوصول'),
            ('10401', '104', 'بدهکاران غیر تجاری'),
            ('10403', '104', 'چکهای دریافتنی درجریان وصول غیرتجاری'),
            ('10404', '104', 'چکهای دریافتنی برگشتی غیرتجاری'),
            ('10405', '104', 'مساعده کارکنان'),
            ('10406', '104', 'وام کارکنان'),
            ('10407', '104', 'مابه التفاوت ارزش افزوده خرید و فروش دریافتنی'),
            ('10408', '104', 'ذخیره مطالبات مشکوک الوصول غیر تجاری'),
            ('10501', '105', 'موجودی کالا'),
            ('10502', '105', 'موجودی کالای نیمه ساخته'),
            ('10503', '105', 'موجودی مواد اولیه مستقیم'),
            ('10504', '105', 'موجودی مواد اولیه کمکی و بسته بندی'),
            ('10505', '105', 'موجودی قطعات ولوازم یدکی'),
            ('10506', '105', 'موجودی ضایعات'),
            ('10507', '105', 'سایر موجودی ها'),
            ('10508', '105', 'ارزش موجودی امانی ما نزد دیگران'),
            ('10509', '105', 'ارزش موجودی در راه'),
            ('10510', '105', 'ذخیره کاهش ارزش موجودی ها'),
            ('10601', '106', 'پیش پرداخت خرید کالا و خدمات'),
            ('10602', '106', 'سپرده بانکی'),
            ('10603', '106', 'پیش پرداخت ارزش افزوده خرید'),
            ('10604', '106', 'سایر پیش پرداخت ها'),
            ('10605', '106', 'سایر سپرده ها'),
            ('20101', '201', 'بهای تمام شده دارایی های ثابت مشهود'),
            ('20102', '201', 'استهلاک انباشته دارایی های ثابت مشهود'),
            ('20103', '201', 'دارایی های ثابت درحال تکمیل'),
            ('20201', '202', 'حق الامتیازها'),
            ('20301', '203', 'سرمایه گذاری در سایر شرکت ها'),
            ('20302', '203', 'سایر سرمایه گذاری ها و مشارکت های مالی'),
            ('20401', '204', 'هزینه های سنوات آتی'),
            ('30101', '301', 'بستانکاران تجاری'),
            ('30102', '301', 'چک های پرداختنی تجاری'),
            ('30201', '302', 'بستانکاران غیرتجاری'),
            ('30202', '302', 'چک های پرداختنی غیر تجاری'),
            ('30203', '302', 'حقوق و دستمزد پرداختنی'),
            ('30204', '302', 'حق بیمه حقوق پرداختنی'),
            ('30205', '302', 'مالیات حقوق پرداختنی'),
            ('30206', '302', 'مالیاتهای تکلیفی پرداختنی'),
            ('30207', '302', 'مابه التفاوت ارزش افزوده خرید و فروش پرداختنی'),
            ('30208', '302', 'ارزش موجودی امانی دیگران نزد ما'),
            ('30301', '303', 'پیش دریافت فروش کالا و خدمات'),
            ('30302', '303', 'پیش دریافت ارزش افزوده فروش'),
            ('30401', '304', 'ذخیره مالیات بر درآمد'),
            ('40101', '401', 'تسهیلات مالی بلندمدت پرداختنی'),
            ('40201', '402', 'ذخیره سنوات کارکنان'),
            ('40202', '402', 'ذخیره عیدی کارکنان'),
            ('40203', '402', 'ذخیره مرخصی کارکنان'),
            ('50101', '501', 'سرمایه صاحبان سهام'),
            ('50201', '502', 'سود(زیان) سنواتی'),
            ('50202', '502', 'سود(زیان) دوره جاری'),
            ('50301', '503', 'اندوخته قانونی'),
            ('50302', '503', 'سایر اندوخته ها'),
            ('60101', '601', 'فروش کالا'),
            ('60102', '601', 'درآمد خدمات'),
            ('60103', '601', 'فروش محصولات'),
            ('60104', '601', 'برگشت از فروش و تخفیفات'),
            ('60105', '601', 'تخفیفات نقدی فروش'),
            ('60201', '602', 'درآمد متفرقه عملیاتی'),
            ('60202', '602', 'فروش مواد اولیه و قطعات'),
            ('60203', '602', 'فروش ضایعات'),
            ('60204', '602', 'فروش نیمه ساخته'),
            ('60205', '602', 'فروش سایر موجودیها'),
            ('60206', '602', 'اضافی انبار'),
            ('60301', '603', 'درآمدهای متفرقه غیر عملیاتی'),
            ('60302', '603', 'سود فروش اموال'),
            ('60303', '603', 'سود تسعیر ارز'),
            ('70101', '701', 'بهای تمام شده کالای فروش رفته'),
            ('70102', '701', 'بهای تمام شده خدمات ارائه شده'),
            ('70103', '701', 'بهای تمام شده محصولات فروش رفته'),
            ('70201', '702', 'مواد مستقیم مصرف شده'),
            ('70202', '702', 'هزینه حمل و تهیه مواد مصرفی'),
            ('70203', '702', 'دستمزد مستقیم تسهیم شده'),
            ('70204', '702', 'سربار مواد غیرمستقیم مصرف شده'),
            ('70205', '702', 'سربار دستمزد غیرمستقیم تسهیم شده'),
            ('70206', '702', 'سربار سایر هزینه های ساخت'),
            ('70301', '703', 'هزینه حقوق و دستمزد اداری'),
            ('70302', '703', 'هزینه سوخت گرمایشی اداری'),
            ('70303', '703', 'هزینه سوخت ونگهداری وسائط نقلیه اداری'),
            ('70304', '703', 'هزینه آب وبرق و تلفن اداری'),
            ('70305', '703', 'هزینه ایاب و ذهاب ومسافرت'),
            ('70306', '703', 'هزینه آبدارخانه وپذیرایی'),
            ('70307', '703', 'هزینه اجاره محل و ماشین های اداری'),
            ('70308', '703', 'هزینه حق بیمه'),
            ('70309', '703', 'هزینه تعمیر و نگهداری اداری'),
            ('70310', '703', 'هزینه مصارف وملزومات اداری'),
            ('70311', '703', 'سایر هزینه های اداری'),
            ('70312', '703', 'هزینه استهلاک دارایی های ثابت اداری'),
            ('70401', '704', 'هزینه حمل و وسائط نقلیه فروش'),
            ('70402', '704', 'هزینه تبلیغات و بازاریابی'),
            ('70403', '704', 'هزینه انبارداری کالای آماده فروش'),
            ('70404', '704', 'هزینه بسته بندی'),
            ('70405', '704', 'هزینه حق العمل کاری'),
            ('70406', '704', 'سایر هزینه های توزیع و فروش'),
            ('70501', '705', 'هزینه کارمزد'),
            ('70502', '705', 'هزینه تسهیلات مالی'),
            ('70503', '705', 'هزینه خدمات مشاوره مالی'),
            ('70504', '705', 'هزینه مطالبات سوخت شده و مشکوک الوصول'),
            ('70505', '705', 'سایر هزینه های مالی'),
            ('70601', '706', 'هزینه های متفرقه عملیاتی'),
            ('70602', '706', 'قیمت تمام شده مواد اولیه و قطعات فروش رفته'),
            ('70603', '706', 'قیمت تمام شده ضایعات فروش رفته'),
            ('70604', '706', 'قیمت تمام شده نیمه ساخته فروش رفته'),
            ('70605', '706', 'قیمت تمام شده سایر موجودیهای فروش رفته'),
            ('70606', '706', 'کسری انبار'),
            ('70701', '707', 'هزینه های متفرقه غیر عملیاتی'),
            ('70702', '707', 'زیان فروش/خروج اموال'),
            ('70703', '707', 'زیان تسعیر ارز'),
            ('80101', '801', 'کنترل هزینه برق'),
            ('80102', '801', 'کنترل هزینه آب'),
            ('80201', '802', 'کنترل حقوق و دستمزد پایه'),
            ('80202', '802', 'کنترل فوق العاده اضافه کاری'),
            ('80901', '809', 'تراز افتتاحیه'),
            ('80902', '809', 'تراز اختتامیه'),
            ('90101', '901', 'حساب های انتظامی عهده ما'),
            ('90102', '901', 'حساب های انتظامی عهده دیگران'),
            ('90201', '902', 'طرف حساب های انتظامی عهده ما'),
            ('90202', '902', 'طرف حساب های انتظامی عهده دیگران')
  ) AS v(code, kol, name);

INSERT INTO coa_default_moen_tafsili_types (moen_code, type_id)
SELECT v.moen, v.type_id
  FROM (VALUES
('10101', 21),
            ('10102', 22),
            ('10103', 23),
            ('10301', 11),
            ('10301', 12),
            ('10301', 13),
            ('10301', 14),
            ('10301', 15),
            ('10301', 16),
            ('10302', 11),
            ('10302', 12),
            ('10302', 13),
            ('10302', 14),
            ('10302', 15),
            ('10302', 16),
            ('10303', 11),
            ('10303', 12),
            ('10303', 13),
            ('10303', 14),
            ('10303', 15),
            ('10303', 16),
            ('10304', 11),
            ('10304', 12),
            ('10304', 13),
            ('10304', 14),
            ('10304', 15),
            ('10304', 16),
            ('10401', 11),
            ('10401', 12),
            ('10401', 13),
            ('10401', 14),
            ('10401', 15),
            ('10401', 16),
            ('10403', 11),
            ('10403', 12),
            ('10403', 13),
            ('10403', 14),
            ('10403', 15),
            ('10403', 16),
            ('10404', 11),
            ('10404', 12),
            ('10404', 13),
            ('10404', 14),
            ('10404', 15),
            ('10404', 16),
            ('10405', 14),
            ('10406', 14),
            ('10508', 11),
            ('10508', 12),
            ('10508', 13),
            ('10508', 14),
            ('10508', 15),
            ('10508', 16),
            ('10509', 11),
            ('10509', 12),
            ('10509', 13),
            ('10509', 14),
            ('10509', 15),
            ('10509', 16),
            ('10601', 11),
            ('10601', 12),
            ('10601', 13),
            ('10601', 14),
            ('10601', 15),
            ('10601', 16),
            ('30101', 11),
            ('30101', 12),
            ('30101', 13),
            ('30101', 14),
            ('30101', 15),
            ('30101', 16),
            ('30102', 11),
            ('30102', 12),
            ('30102', 13),
            ('30102', 14),
            ('30102', 15),
            ('30102', 16),
            ('30201', 11),
            ('30201', 12),
            ('30201', 13),
            ('30201', 14),
            ('30201', 15),
            ('30201', 16),
            ('30202', 11),
            ('30202', 12),
            ('30202', 13),
            ('30202', 14),
            ('30202', 15),
            ('30202', 16),
            ('30203', 14),
            ('30208', 11),
            ('30208', 12),
            ('30208', 13),
            ('30208', 14),
            ('30208', 15),
            ('30208', 16),
            ('30301', 11),
            ('30301', 12),
            ('30301', 13),
            ('30301', 14),
            ('30301', 15),
            ('30301', 16),
            ('40201', 14),
            ('40202', 14),
            ('40203', 14),
            ('50101', 13),
            ('70201', 32),
            ('70202', 32),
            ('70203', 32),
            ('70204', 32),
            ('70205', 32),
            ('70206', 32),
            ('70301', 31),
            ('70302', 31),
            ('70303', 31),
            ('70304', 31),
            ('70305', 31),
            ('70306', 31),
            ('70307', 31),
            ('70308', 31),
            ('70309', 31),
            ('70310', 31),
            ('70311', 31),
            ('70312', 31),
            ('90102', 11),
            ('90102', 12),
            ('90102', 13),
            ('90102', 14),
            ('90102', 15),
            ('90102', 16),
            ('90201', 11),
            ('90201', 12),
            ('90201', 13),
            ('90201', 14),
            ('90201', 15),
            ('90201', 16)
  ) AS v(moen, type_id);

INSERT INTO coa_default_tafsilis (moen_code, code, type_id, name)
SELECT v.moen, v.code, v.type_id, v.name
  FROM (VALUES
('10302', '0000001', 0, 'چک های دریافتنی تجاری'),
            ('10303', '0000001', 0, 'چک های دریافتنی در جریان وصول تجاری'),
            ('10304', '0000001', 0, 'چک های دریافتنی برگشتی تجاری'),
            ('10407', '0000001', 0, 'مالیات ارزش افزوده دریافتنی'),
            ('10407', '0000002', 0, 'عوارض ارزش افزوده دریافتنی'),
            ('10501', '0000001', 0, 'موجودی کالاهای خریداری شده'),
            ('10501', '0000002', 0, 'موجودی محصولات'),
            ('10502', '0000001', 0, 'محصولات نیمه ساخته'),
            ('10503', '0000001', 0, 'موجودی مواد خام'),
            ('10504', '0000001', 0, 'موجودی مواد خام کمکی'),
            ('10505', '0000001', 0, 'قطعات و لوازم یدکی'),
            ('10507', '0000001', 0, 'قطعات و لوازم عمومی'),
            ('10603', '0000001', 0, 'پیش پرداخت ارزش افزوده خرید'),
            ('20101', '0000001', 0, 'زمین'),
            ('20101', '0000002', 0, 'ساختمان'),
            ('20101', '0000003', 0, 'تاسیسات'),
            ('20101', '0000004', 0, 'ماشین آلات'),
            ('20101', '0000005', 0, 'ابزار آلات'),
            ('20101', '0000006', 0, 'قالب ها'),
            ('20101', '0000007', 0, 'وسایط نقلیه'),
            ('20101', '0000008', 0, 'اثاثه و منصوبات'),
            ('20101', '0000009', 0, 'سایر دارایی های ثابت مشهود'),
            ('20102', '0000002', 0, 'ساختمان'),
            ('20102', '0000003', 0, 'تاسیسات'),
            ('20102', '0000004', 0, 'ماشین آلات'),
            ('20102', '0000005', 0, 'ابزار آلات'),
            ('20102', '0000006', 0, 'قالب ها'),
            ('20102', '0000007', 0, 'وسایط نقلیه'),
            ('20102', '0000008', 0, 'اثاثه و منصوبات'),
            ('20102', '0000009', 0, 'سایر دارایی های ثابت مشهود'),
            ('30102', '0000001', 0, 'چک های پرداختنی تجاری'),
            ('30207', '0000001', 0, 'مالیات ارزش افزوده پرداختنی'),
            ('30207', '0000002', 0, 'عوارض ارزش افزوده پرداختنی'),
            ('30302', '0000001', 0, 'پیش دریافت ارزش افزوده فروش'),
            ('50201', '0000001', 0, 'سود(زیان) سنواتی'),
            ('50202', '0000001', 0, 'سود(زیان) دوره جاری'),
            ('60101', '0000001', 0, 'فروش کالا'),
            ('60105', '0000001', 0, 'تخفیفات دریافت'),
            ('60201', '0000001', 0, 'درآمدهای متفرقه عملیاتی'),
            ('60201', '0000002', 0, 'اضافات فاکتور فروش'),
            ('60201', '0000003', 0, 'کسورات رسید خرید'),
            ('60201', '0000004', 0, 'تخفیفات قبض پرداخت'),
            ('60301', '0000001', 0, 'درآمدهای متفرقه غیر عملیاتی'),
            ('70101', '0000001', 0, 'بهای تمام شده کالای فروش رفته'),
            ('70102', '0000001', 0, 'هزینه سهم کارکن'),
            ('70402', '0000001', 0, 'هزینه تبلیغات و بازاریابی'),
            ('70406', '0000001', 0, 'هزینه سهم کارکن'),
            ('70601', '0000001', 0, 'هزینه های متفرقه عملیاتی'),
            ('70601', '0000002', 0, 'کسورات فاکتور فروش'),
            ('70601', '0000003', 0, 'تخفیفات قبض دریافت'),
            ('70701', '0000001', 0, 'هزینه های متفرقه غیر عملیاتی'),
            (NULL, '1100001', 11, 'خریداران متفرقه'),
            (NULL, '1100002', 11, 'فروشندگان متفرقه'),
            (NULL, '1200001', 12, 'بازاریابان متفرقه'),
            (NULL, '1300001', 13, 'شرکای متفرقه'),
            (NULL, '1400001', 14, 'کارکنان متفرقه'),
            (NULL, '1500001', 15, 'رانندگان متفرقه'),
            (NULL, '1600001', 16, 'سایر اشخاص متفرقه')
  ) AS v(moen, code, type_id, name);

-- تابع seed: همان نتیجه‌ی قبلی، این بار از کاتالوگ
CREATE OR REPLACE FUNCTION seed_default_chart_of_accounts(p_tenant UUID)
RETURNS INT AS $$
DECLARE
    v_count INT := 0;
    n INT;
BEGIN
    IF EXISTS (SELECT 1 FROM ledger_accounts WHERE tenant_id = p_tenant) THEN
        RETURN 0;
    END IF;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, NULL, c.code, c.name, c.account_type, c.nature, 0, c.code, FALSE, TRUE, TRUE
      FROM coa_default_accounts c WHERE c.level = 0;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv, atr)
    SELECT p_tenant, g.id, c.code, c.name, g.account_type,
           CASE c.atr WHEN 2 THEN 'debit'::account_nature_enum
                      WHEN 3 THEN 'credit'::account_nature_enum
                      ELSE g.nature END,
           1, g.code || '/' || c.code, FALSE, FALSE, TRUE, c.atr
      FROM coa_default_accounts c
      JOIN ledger_accounts g ON g.tenant_id = p_tenant AND g.code = c.parent_code
     WHERE c.level = 1;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, k.id, c.code, c.name, k.account_type, k.nature, 2, k.path || '/' || c.code, TRUE, FALSE, TRUE
      FROM coa_default_accounts c
      JOIN ledger_accounts k ON k.tenant_id = p_tenant AND k.code = c.parent_code
     WHERE c.level = 2;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO moen_tafsili_types (tenant_id, moen_id, type_id)
    SELECT p_tenant, m.id, c.type_id
      FROM coa_default_moen_tafsili_types c
      JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code;

    INSERT INTO tafsili_accounts (tenant_id, type_id, moen_id, code, name, rsv)
    SELECT p_tenant, c.type_id, m.id, c.code, c.name, TRUE
      FROM coa_default_tafsilis c
      LEFT JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ═══ ۲. دوره‌ی مالی: منع هم‌پوشانی ═════════════════════════════════════
DO $$
DECLARE r RECORD;
BEGIN
    SELECT a.tenant_id, a.name AS a_name, b.name AS b_name INTO r
      FROM fiscal_years a JOIN fiscal_years b
        ON a.tenant_id = b.tenant_id AND a.id < b.id
       AND daterange(a.start_date, a.end_date, '[]') && daterange(b.start_date, b.end_date, '[]')
     LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'دوره‌های مالی هم‌پوشان در شرکت %: «%» و «%» — پیش از این migration یکی را اصلاح یا حذف کنید',
            r.tenant_id, r.a_name, r.b_name;
    END IF;
END $$;
-- منع هم‌پوشانی با trigger (بدون نیاز به افزونه‌ی btree_gist و مجوز نصبش).
-- قفل advisory برای هر شرکت، ثبت هم‌زمان دو دوره را هم سریالی می‌کند.
-- کد خطای 23P01 (exclusion_violation) همان است که repository به پیام خوانا
-- (FISCAL_YEAR_DATE_CONFLICT) تبدیل می‌کند.
CREATE OR REPLACE FUNCTION fiscal_years_no_overlap() RETURNS trigger AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('fiscal_years:' || NEW.tenant_id::text));
    IF EXISTS (SELECT 1 FROM fiscal_years f
                WHERE f.tenant_id = NEW.tenant_id AND f.id <> NEW.id
                  AND f.start_date <= NEW.end_date AND NEW.start_date <= f.end_date) THEN
        RAISE EXCEPTION 'دوره‌ی مالی با دوره‌ی دیگری هم‌پوشانی دارد' USING ERRCODE = '23P01';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_fiscal_years_no_overlap
    BEFORE INSERT OR UPDATE OF tenant_id, start_date, end_date ON fiscal_years
    FOR EACH ROW EXECUTE FUNCTION fiscal_years_no_overlap();

-- ═══ ۳. موتور ثبت سند ═══════════════════════════════════════════════════
-- فیلدهای ثبت: AmountKey و DetailKey — قرارداد پایدار بین حسابداری و ماژول‌ها
CREATE TABLE posting_field_definitions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key         VARCHAR(64) NOT NULL UNIQUE CHECK (key ~ '^[A-Z][A-Z0-9_]*$'),
    field_type  VARCHAR(10) NOT NULL CHECK (field_type IN ('amount', 'detail')),
    title       VARCHAR(200) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE posting_document_types (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                 VARCHAR(64) NOT NULL UNIQUE CHECK (code ~ '^[A-Z][A-Z0-9_]*$'),
    title                VARCHAR(200) NOT NULL,
    description_template VARCHAR(500) NOT NULL DEFAULT '',
    status               VARCHAR(10) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'inactive')),
    revision             INT NOT NULL DEFAULT 1,   -- هر تغییر ساختاری؛ برای invalidation کش
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE posting_contract_fields (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_type_id UUID NOT NULL REFERENCES posting_document_types(id) ON DELETE CASCADE,
    field_id         UUID NOT NULL REFERENCES posting_field_definitions(id),
    is_required      BOOLEAN NOT NULL DEFAULT TRUE,
    sequence         INT NOT NULL DEFAULT 0,
    UNIQUE (document_type_id, field_id)
);
CREATE INDEX idx_posting_contract_doc ON posting_contract_fields (document_type_id);

-- ردیف قالب: فقط معین (کل از رابطه‌ی معین استخراج می‌شود) و یک تفصیلی
CREATE TABLE posting_template_lines (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_type_id     UUID NOT NULL REFERENCES posting_document_types(id) ON DELETE CASCADE,
    sequence             INT NOT NULL,
    title                VARCHAR(200) NOT NULL,
    amount_field_id      UUID NOT NULL REFERENCES posting_field_definitions(id),
    posting_side         VARCHAR(6) NOT NULL CHECK (posting_side IN ('debit', 'credit')),
    default_moen_code    VARCHAR(10) REFERENCES coa_default_accounts(code),
    detail_source        VARCHAR(12) NOT NULL DEFAULT 'none' CHECK (detail_source IN ('none', 'fixed', 'from_request')),
    default_tafsili_id   UUID REFERENCES coa_default_tafsilis(id),  -- detail_source = fixed
    detail_field_id      UUID REFERENCES posting_field_definitions(id), -- detail_source = from_request
    description_template VARCHAR(500) NOT NULL DEFAULT '',
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- قاعده‌ی تفصیلی صریح است؛ NULL به‌تنهایی معنی FromRequest نمی‌دهد
    CHECK (detail_source <> 'from_request' OR detail_field_id IS NOT NULL),
    CHECK (detail_source =  'from_request' OR detail_field_id IS NULL),
    CHECK (detail_source =  'fixed' OR default_tafsili_id IS NULL)
);
CREATE INDEX idx_posting_lines_doc ON posting_template_lines (document_type_id, sequence);

-- override حساب هر شرکت برای یک ردیف قالب — فقط تفاوت‌ها
CREATE TABLE company_posting_overrides (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    template_line_id UUID NOT NULL REFERENCES posting_template_lines(id) ON DELETE CASCADE,
    moen_id          UUID NOT NULL REFERENCES ledger_accounts(id),
    tafsili_id       UUID REFERENCES tafsili_accounts(id),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by       UUID REFERENCES users(id),
    UNIQUE (tenant_id, template_line_id)
);

-- ممیزی اقدام‌های مدیر پلتفرم روی قالب‌ها (ممیزی حسابداری به شرکت گره خورده)
CREATE TABLE posting_admin_audit (
    id          BIGSERIAL PRIMARY KEY,
    admin_id    UUID,
    entity_type VARCHAR(30) NOT NULL,
    entity_id   UUID,
    action      VARCHAR(30) NOT NULL,
    detail      JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_posting_admin_audit_entity ON posting_admin_audit (entity_type, entity_id, created_at DESC);

-- ═══ ۴. ردیابی مبدأ و idempotency ═════════════════════════════════════
ALTER TABLE journal_entries
    ADD COLUMN posting_document_type_id UUID REFERENCES posting_document_types(id),
    ADD COLUMN source_module            VARCHAR(50),
    ADD COLUMN source_document_type     VARCHAR(64),
    ADD COLUMN source_document_id       VARCHAR(100),
    ADD COLUMN source_document_number   VARCHAR(100),
    ADD COLUMN source_revision          BIGINT;
-- یک سند فعال برای هر مدرک مبدأ؛ دو درخواست هم‌زمان هم نمی‌توانند دو سند بسازند
CREATE UNIQUE INDEX uq_journal_source_document
    ON journal_entries (tenant_id, source_module, source_document_type, source_document_id)
    WHERE source_document_id IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE journal_lines
    ADD COLUMN template_line_id UUID REFERENCES posting_template_lines(id);
-- «ردیف قالب در سندی استفاده شده؟» — بدون این، فهرست قالب‌ها کل ردیف‌ها را اسکن می‌کرد
CREATE INDEX idx_journal_lines_template_line ON journal_lines (template_line_id) WHERE template_line_id IS NOT NULL;
CREATE INDEX idx_journal_entries_posting_type ON journal_entries (posting_document_type_id) WHERE posting_document_type_id IS NOT NULL;

-- ═══ ۵. مجوزهای تنظیم حساب قالب‌ها در شرکت ═══════════════════════════
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:posting:read',   'ACC', 'posting', 'read',   'مشاهده‌ی تنظیم حساب قالب‌های ثبت سند خودکار'),
  ('acc:posting:manage', 'ACC', 'posting', 'manage', 'تغییر حساب قالب‌های ثبت سند خودکار برای شرکت')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
 WHERE r.is_system = TRUE AND r.name = 'admin' AND p.code IN ('acc:posting:read', 'acc:posting:manage')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
 WHERE r.is_system = TRUE AND r.name = 'accountant' AND p.code = 'acc:posting:read'
ON CONFLICT DO NOTHING;

-- ═══ ۶. تفصیلی هر موجودیت، مستقیم روی خود موجودیت ═══════════════════
-- رابطه‌ی یک‌به‌یک و طبیعی؛ بدون جدول نگاشت. ماژول هنگام ثبت سند همین
-- شناسه را در درخواست موتور می‌فرستد (بدون جست‌وجو). RESTRICT: تفصیلیِ
-- متصل به موجودیت حذف نمی‌شود. UNIQUE: یک تفصیلی به دو موجودیت وصل نمی‌شود.
ALTER TABLE customers      ADD COLUMN accounting_detail_id UUID REFERENCES tafsili_accounts(id) ON DELETE RESTRICT;
ALTER TABLE suppliers      ADD COLUMN accounting_detail_id UUID REFERENCES tafsili_accounts(id) ON DELETE RESTRICT;
ALTER TABLE bank_accounts  ADD COLUMN accounting_detail_id UUID REFERENCES tafsili_accounts(id) ON DELETE RESTRICT;
ALTER TABLE cash_boxes     ADD COLUMN accounting_detail_id UUID REFERENCES tafsili_accounts(id) ON DELETE RESTRICT;
ALTER TABLE pay_employees  ADD COLUMN accounting_detail_id UUID REFERENCES tafsili_accounts(id) ON DELETE RESTRICT;
CREATE UNIQUE INDEX uq_customers_detail     ON customers (accounting_detail_id)     WHERE accounting_detail_id IS NOT NULL;
CREATE UNIQUE INDEX uq_suppliers_detail     ON suppliers (accounting_detail_id)     WHERE accounting_detail_id IS NOT NULL;
CREATE UNIQUE INDEX uq_bank_accounts_detail ON bank_accounts (accounting_detail_id) WHERE accounting_detail_id IS NOT NULL;
CREATE UNIQUE INDEX uq_cash_boxes_detail    ON cash_boxes (accounting_detail_id)    WHERE accounting_detail_id IS NOT NULL;
CREATE UNIQUE INDEX uq_pay_employees_detail ON pay_employees (accounting_detail_id) WHERE accounting_detail_id IS NOT NULL;
